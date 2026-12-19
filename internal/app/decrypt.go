package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"filippo.io/age"
	"filippo.io/age/armor"
	"github.com/rafidalhaque/agedesk/internal/crypt"
	"github.com/rafidalhaque/agedesk/internal/inspect"
	"github.com/rafidalhaque/agedesk/internal/keys"
	"github.com/rafidalhaque/agedesk/internal/pack"
	"github.com/rafidalhaque/agedesk/internal/recipients"
	"github.com/rafidalhaque/agedesk/internal/secure"
	"github.com/rafidalhaque/agedesk/internal/vault"
)

var errNoPreview = errors.New("this file can't be previewed")

// Preview limits (OQ-18): small text and a few image types, in memory only.
const (
	PreviewTextMax  = 1 << 20  // 1 MiB
	PreviewImageMax = 10 << 20 // 10 MiB
)

// DecryptItem is one input of a decrypt, with what is known from its header
// alone (nothing is unlocked) and the output it will get.
type DecryptItem struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Armor bool   `json:"armor"`
	// Passphrase: the file needs a passphrase (scrypt-only). WorkFactor is its cost.
	Passphrase bool `json:"passphrase"`
	WorkFactor int  `json:"workFactor,omitempty"`
	// CanExtract: the name ends in .tar.age / .zip.age, so "Extract folder" is
	// offered (OQ-40). Extract is whether this plan extracts it.
	CanExtract bool `json:"canExtract"`
	Extract    bool `json:"extract"`
	// Output is the file (or folder) that will be created.
	Output  string `json:"output"`
	OutName string `json:"outName"`
	Renamed bool   `json:"renamed"`
	// Replaces: Overwrite is on and the output exists (the UI confirms).
	Replaces bool   `json:"replaces"`
	Error    *Error `json:"error,omitempty"`
}

func packedName(name string) bool {
	l := strings.ToLower(name)
	return strings.HasSuffix(l, ".tar.age") || strings.HasSuffix(l, ".zip.age")
}

// PlanDecrypt reads each file's header and names the output: ".age" is
// stripped, other names get ".decrypted" (OQ-38), a taken name gets "(2)"
// unless overwrite is set (Advanced). A packed folder becomes a folder when
// extract is on (never overwritten). Nothing is written or unlocked.
func (s *CryptoService) PlanDecrypt(paths []string, outDir string, extract, overwrite bool) ([]DecryptItem, error) {
	if outDir != "" {
		if fi, err := os.Stat(outDir); err != nil || !fi.IsDir() {
			return nil, wrap(errOutputNotFolder)
		}
	}
	return planDecrypt(paths, outDir, extract, overwrite), nil
}

func planDecrypt(paths []string, outDir string, extract, overwrite bool) []DecryptItem {
	out := make([]DecryptItem, 0, len(paths))
	used := map[string]bool{}
	inputs := map[string]bool{}
	for _, p := range paths {
		inputs[filepath.Clean(p)] = true
	}
	for _, p := range paths {
		it := DecryptItem{Path: p, Name: filepath.Base(p)}
		fail := func(err error) { it.Error = ToError(err); out = append(out, it) }
		fi, err := os.Stat(p)
		if err != nil {
			fail(err)
			continue
		}
		if !fi.Mode().IsRegular() {
			fail(fs.ErrInvalid)
			continue
		}
		it.Size = fi.Size()
		f, err := os.Open(p)
		if err != nil {
			fail(err)
			continue
		}
		h, _, err := crypt.ReadHeader(f)
		f.Close()
		if err != nil {
			fail(err)
			continue
		}
		it.Armor, it.Passphrase = h.Armored, h.IsPassphrase()
		if it.Passphrase {
			if it.WorkFactor = h.WorkFactor(); it.WorkFactor > crypt.MaxWorkFactor {
				// Same wording as age, so Describe reads the number (OQ-22).
				fail(fmt.Errorf("scrypt work factor too large: %d", it.WorkFactor))
				continue
			}
		}
		dir := outDir
		if dir == "" {
			dir = filepath.Dir(p)
		}
		it.CanExtract = packedName(it.Name)
		it.Extract = extract && it.CanExtract
		var want string
		if it.Extract {
			want = filepath.Join(dir, pack.FolderName(p))
		} else {
			want = filepath.Join(dir, filepath.Base(crypt.DecryptedName(p)))
		}
		it.Output = want
		if overwrite && !it.Extract {
			if inputs[filepath.Clean(want)] || used[want] {
				it.Error = ToError(crypt.ErrSameFile)
			}
			it.Replaces = it.Error == nil && exists(want)
		} else {
			for n := 2; used[it.Output] || exists(it.Output); n++ {
				if n > 9999 {
					it.Error = ToError(fs.ErrExist)
					break
				}
				it.Output = crypt.AlternativeName(want, n)
			}
		}
		it.Renamed = it.Output != want
		it.OutName = filepath.Base(it.Output)
		used[it.Output] = true
		out = append(out, it)
	}
	return out
}

// DecryptRequest starts a decrypt job.
type DecryptRequest struct {
	Paths []string `json:"paths"`
	// Passphrase is used for passphrase files only.
	Passphrase string `json:"passphrase"`
	// OutDir "" = next to the originals.
	OutDir string `json:"outDir"`
	// Extract unpacks .tar.age / .zip.age into a folder; false keeps the archive file.
	Extract bool `json:"extract"`
	// Overwrite replaces existing outputs (Advanced; still temp file + rename).
	Overwrite bool `json:"overwrite"`
}

// keySet is the unlocked identities a job may use (D-009: tried one at a
// time, native first). Plugin keys are only used when the plugin is
// approved; skipped says why one wasn't.
type keySet struct {
	ids     []age.Identity
	named   []vault.NamedIdentity
	skipped error  // why a plugin key was left out (not approved, not installed)
	plugin  string // ... and which plugin
}

// keysFor builds the identities for a decrypt. It fails with vault-locked
// when the vault is locked.
func (s *CryptoService) keysFor() (*keySet, error) {
	all, err := s.a.vault.Identities(s.a.bridge.ClientUI(), nil)
	if err != nil {
		return nil, err
	}
	ks := &keySet{}
	for _, ni := range all {
		if ni.Key.Plugin != "" {
			if _, err := s.a.trust.Require(ni.Key.Plugin); err != nil {
				ks.skipped, ks.plugin = err, ni.Key.Plugin
				continue
			}
		}
		ks.ids = append(ks.ids, ni.Identity)
		ks.named = append(ks.named, ni)
	}
	return ks, nil
}

// opened says which key opened the file (res.Matched indexes ks.ids).
func (ks *keySet) opened(res *crypt.DecryptResult, h *crypt.Header) (label, class string) {
	if res != nil && res.Matched >= 0 && ks != nil && res.Matched < len(ks.named) {
		k := ks.named[res.Matched].Key
		return k.Label, string(k.Badge.PQ)
	}
	if h != nil && h.IsPassphrase() {
		return "", "passphrase"
	}
	return "", "unknown"
}

// protection is the history word for a header.
func protection(h *crypt.Header) string {
	switch {
	case h == nil:
		return "unknown"
	case h.IsPassphrase():
		return "passphrase"
	}
	switch inspect.Postquantum(h.Types()) {
	case "yes":
		return "pq"
	case "no":
		return "classic"
	}
	return "unknown"
}

// decryptError adds what the "not locked for you" screen needs to a no-match
// error: how many keys were tried and what the file is locked with.
func decryptError(err error, ks *keySet, h *crypt.Header) *Error {
	if ks != nil && ks.skipped != nil {
		var nm *crypt.NoMatchError
		if errors.As(err, &nm) || errors.Is(err, crypt.ErrNoIdentities) {
			err = ks.skipped // an unapproved plugin key might have been the one
		}
	}
	e := ToError(err)
	if e.Kind == KindPluginNotFound && ks != nil {
		// Not installed: the same screen as age's own "needs plugin" error.
		e.Kind, e.Message, e.Next = "needs-plugin", "errors.needs-plugin.message", "errors.needs-plugin.next"
		e.param("plugin", ks.plugin)
	}
	if e.Kind == "no-match" {
		n := 0
		if ks != nil {
			n = len(ks.ids)
		}
		e.param("keys", n)
		if h != nil {
			e.param("recipients", len(h.Types()))
			e.param("pq", inspect.Postquantum(h.Types()))
		}
	}
	return e
}

type decryptJob struct {
	items      []DecryptItem
	ks         *keySet
	keysErr    error
	passphrase string
	overwrite  bool
	private    bool
}

func (s *CryptoService) prepareDecrypt(req DecryptRequest) (*decryptJob, error) {
	set := s.a.settings.get()
	if req.Overwrite && set.Mode != "advanced" {
		return nil, errAdvancedOnly
	}
	if len(req.Paths) == 0 {
		return nil, fs.ErrNotExist
	}
	if req.OutDir != "" {
		if fi, err := os.Stat(req.OutDir); err != nil || !fi.IsDir() {
			return nil, errOutputNotFolder
		}
	}
	j := &decryptJob{items: planDecrypt(req.Paths, req.OutDir, req.Extract, req.Overwrite),
		passphrase: req.Passphrase, overwrite: req.Overwrite, private: set.PrivateOutput}
	j.ks, j.keysErr = s.keysFor()
	var first error
	ok, needKeys, needPass := 0, false, false
	for _, it := range j.items {
		if it.Error != nil {
			if first == nil {
				first = it.Error
			}
			continue
		}
		ok++
		if it.Passphrase {
			needPass = true
		} else {
			needKeys = true
		}
	}
	switch {
	case ok == 0:
		return nil, first
	case needPass && req.Passphrase == "" && !needKeys:
		return nil, crypt.ErrPassphraseRequired
	case needKeys && j.keysErr != nil && !needPass:
		return nil, j.keysErr // vault-locked: the UI offers to unlock
	}
	return j, nil
}

// StartDecrypt validates the request and starts a job (files in order, each
// into its own output). It returns the job id; failures before anything
// runs (nothing readable, locked vault, passphrase missing) come back here.
// Files that fail later (wrong passphrase, no matching key, damaged) get a
// per-file error in job:done.
func (s *CryptoService) StartDecrypt(req DecryptRequest) (string, error) {
	j, err := s.prepareDecrypt(req)
	if err != nil {
		return "", wrap(err)
	}
	id, ctx := s.newJob()
	jobs := make([]jobItem, len(j.items))
	for i, it := range j.items {
		jobs[i] = jobItem{Path: it.Path, Name: it.Name, Size: it.Size, Err: it.Error}
	}
	go s.runItems(ctx, id, jobs, true, func(i int, report crypt.ProgressFunc) JobResult {
		return s.decryptOne(ctx, j, j.items[i], report)
	})
	return id, nil
}

func (s *CryptoService) decryptOne(ctx context.Context, j *decryptJob, it DecryptItem, report crypt.ProgressFunc) JobResult {
	r := JobResult{Input: it.Path}
	var ids []age.Identity
	switch {
	case it.Passphrase:
		if j.passphrase == "" {
			r.Error = ToError(crypt.ErrPassphraseRequired)
			return r
		}
	case j.keysErr != nil:
		r.Error = ToError(j.keysErr)
		return r
	default:
		ids = j.ks.ids
	}
	dopts := crypt.DecryptOptions{Total: it.Size}
	if it.Passphrase {
		dopts.Passphrase = j.passphrase
	}
	var res *crypt.DecryptResult
	var err error
	if it.Extract {
		eo := pack.ExtractOptions{Private: j.private, StripRoot: true, Progress: pack.ProgressFunc(report), MaxTotalSize: extractLimit(filepath.Dir(it.Output))}
		var rep *pack.ExtractReport
		rep, res, err = pack.DecryptAndExtract(ctx, it.Path, filepath.Dir(it.Output), it.OutName, ids, dopts, eo)
		if err == nil {
			r.Kind, r.Output, r.Files, r.Skipped = "folder", rep.Dir, rep.Files, len(rep.Skipped)
			r.Bytes = rep.Bytes
		}
	} else {
		dopts.Progress = report
		fo := crypt.DecryptFileOptions{DecryptOptions: dopts, Overwrite: j.overwrite, Private: j.private}
		_, res, err = crypt.DecryptFile(ctx, it.Path, it.Output, ids, fo)
		if err == nil {
			r.Kind, r.Output, r.Bytes = "file", it.Output, res.Written
		}
	}
	var h *crypt.Header
	if res != nil {
		h = res.Header
	}
	if err != nil {
		r.Output, r.Kind = "", ""
		r.Error = decryptError(err, j.ks, h)
		return r
	}
	r.OpenedWith, r.OpenedClass = j.ks.opened(res, h)
	s.a.vault.AddHistory(vault.HistoryEntry{Action: "decrypt", Name: it.Name, Protection: protection(h)})
	return r
}

// ---- preview ------------------------------------------------------------

// Preview is a decrypted file shown without writing it to disk (OQ-18).
type Preview struct {
	Kind    string `json:"kind"` // text | image
	Name    string `json:"name"` // decrypted name
	Size    int64  `json:"size"`
	Text    string `json:"text,omitempty"`
	DataURL string `json:"dataUrl,omitempty"`
	Mime    string `json:"mime,omitempty"`
}

var imageMimes = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".gif": "image/gif", ".webp": "image/webp"}

// Preview decrypts a small text or image file in memory (text ≤ 1 MiB,
// png/jpg/gif/webp ≤ 10 MiB; no SVG or PDF). It's opt-in per file; the page
// drops the result when it's hidden, on navigation and when the vault locks.
func (s *CryptoService) Preview(path, passphrase string) (Preview, error) {
	items := planDecrypt([]string{path}, "", false, false)
	it := items[0]
	if it.Error != nil {
		return Preview{}, it.Error
	}
	name := filepath.Base(crypt.DecryptedName(path))
	mime := imageMimes[strings.ToLower(filepath.Ext(name))]
	limit := int64(PreviewTextMax)
	if mime != "" {
		limit = PreviewImageMax
	}
	var ids []age.Identity
	var ks *keySet
	switch {
	case it.Passphrase && passphrase == "":
		return Preview{}, wrap(crypt.ErrPassphraseRequired)
	case !it.Passphrase:
		var err error
		if ks, err = s.keysFor(); err != nil {
			return Preview{}, wrap(err)
		}
		ids = ks.ids
	}
	f, err := os.Open(path)
	if err != nil {
		return Preview{}, wrap(err)
	}
	defer f.Close()
	opts := crypt.DecryptOptions{}
	if it.Passphrase {
		opts.Passphrase = passphrase
	}
	ctx, cancel := context.WithCancel(s.a.ctx)
	defer cancel()
	r, res, err := crypt.NewDecryptReader(ctx, f, ids, opts)
	if err != nil {
		return Preview{}, wrap(decryptError(err, ks, hdr(res)))
	}
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	defer secure.Zero(data)
	if err != nil {
		return Preview{}, wrap(decryptError(err, ks, hdr(res)))
	}
	if int64(len(data)) > limit {
		return Preview{}, wrap(crypt.ErrTooLarge)
	}
	p := Preview{Name: name, Size: int64(len(data))}
	if mime != "" {
		if http.DetectContentType(data) != mime {
			return Preview{}, wrap(errNoPreview)
		}
		p.Kind, p.Mime = "image", mime
		p.DataURL = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
		return p, nil
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return Preview{}, wrap(errNoPreview)
	}
	p.Kind, p.Text = "text", string(data)
	return p, nil
}

func hdr(r *crypt.DecryptResult) *crypt.Header {
	if r == nil {
		return nil
	}
	return r.Header
}

// ---- text ---------------------------------------------------------------

// DecryptTextRequest is pasted locked text.
type DecryptTextRequest struct {
	Text       string `json:"text"`
	Passphrase string `json:"passphrase"`
}

// DecryptedText is the message. It is secret: the UI shows it, copies it
// with the secret clipboard and drops it on Hide / navigation / lock.
type DecryptedText struct {
	Text        string `json:"text"`
	Chars       int    `json:"chars"`
	OpenedWith  string `json:"openedWith,omitempty"`
	OpenedClass string `json:"openedClass"`
	// Passphrase tells the UI the message was locked with a passphrase.
	Passphrase bool `json:"passphrase"`
}

// DecryptText opens pasted armored (or binary) text in memory. A passphrase
// message without a passphrase fails with passphrase-required so the UI can
// ask for it.
func (s *CryptoService) DecryptText(req DecryptTextRequest) (DecryptedText, error) {
	in := []byte(strings.TrimSpace(req.Text))
	if len(in) == 0 {
		return DecryptedText{}, wrap(crypt.ErrNotAgeFile)
	}
	if len(in) > 2*crypt.MaxTextSize {
		return DecryptedText{}, wrap(crypt.ErrTooLarge)
	}
	h, _, err := crypt.ReadHeader(bytes.NewReader(in))
	if err != nil {
		return DecryptedText{}, wrap(err)
	}
	opts := crypt.DecryptOptions{}
	var ks *keySet
	var ids []age.Identity
	if h.IsPassphrase() {
		if wf := h.WorkFactor(); wf > crypt.MaxWorkFactor {
			return DecryptedText{}, wrap(fmt.Errorf("scrypt work factor too large: %d", wf))
		}
		if req.Passphrase == "" {
			return DecryptedText{}, wrap(crypt.ErrPassphraseRequired)
		}
		opts.Passphrase = req.Passphrase
	} else if ks, err = s.keysFor(); err != nil {
		return DecryptedText{}, wrap(err)
	} else {
		ids = ks.ids
	}
	pt, res, err := crypt.DecryptText(in, ids, opts)
	if err != nil {
		return DecryptedText{}, wrap(decryptError(err, ks, h))
	}
	defer secure.Zero(pt)
	if !utf8.Valid(pt) {
		return DecryptedText{}, wrap(keys.ErrNotUTF8)
	}
	with, class := ks.opened(res, h)
	s.a.vault.AddHistory(vault.HistoryEntry{Action: "decrypt", Protection: protection(h)})
	return DecryptedText{Text: string(pt), Chars: utf8.RuneCount(pt), OpenedWith: with, OpenedClass: class,
		Passphrase: h.IsPassphrase()}, nil
}

// SavePlainText writes a decrypted message to path (owner-only where the OS
// allows). It never replaces a file unless overwrite is set.
func (s *CryptoService) SavePlainText(text, path string, overwrite bool) error {
	b := []byte(text)
	defer secure.Zero(b)
	return wrap(secure.WriteFileAtomic(path, b, s.a.settings.get().PrivateOutput, overwrite))
}

// ---- inspect ------------------------------------------------------------

// InspectSizes is the size breakdown (the parts add up to the file size).
type InspectSizes struct {
	Header     int64 `json:"header"`
	Armor      int64 `json:"armor"`
	Overhead   int64 `json:"overhead"`
	MinPayload int64 `json:"minPayload"`
	MaxPayload int64 `json:"maxPayload"`
	MinPadding int64 `json:"minPadding"`
	MaxPadding int64 `json:"maxPadding"`
}

// InspectResult is the header of a file, read without unlocking anything
// (OQ-17: the contents aren't checked).
type InspectResult struct {
	Path              string              `json:"path"`
	Name              string              `json:"name"`
	Dir               string              `json:"dir"`
	Size              int64               `json:"size"`
	Version           string              `json:"version"`
	Postquantum       string              `json:"postquantum"` // yes | no | unknown
	Armor             bool                `json:"armor"`
	StanzaTypes       []string            `json:"stanza_types"`
	Sizes             InspectSizes        `json:"sizes"`
	Types             []inspect.TypeCount `json:"types"`
	Passphrase        bool                `json:"passphrase"`
	WorkFactor        int                 `json:"workFactor,omitempty"`
	WorkFactorTooHigh bool                `json:"workFactorTooHigh,omitempty"`
	Recipients        int                 `json:"recipients"`
	// Matches are keys of mine / contacts that can or probably can open it (OQ-06).
	Matches []inspect.Match `json:"matches"`
	// Checked says whether unlocked keys were tried (vault unlocked) or only
	// public tags were compared.
	Checked        bool `json:"checked"`
	HeaderTampered bool `json:"headerTampered,omitempty"`
	// JSON is exactly what `age-inspect --json` prints (Advanced view).
	JSON string `json:"json"`
}

// Inspect reads the header of path. With the vault unlocked it also says
// which of the user's native keys can open the file ("Can open: Work key");
// SSH and tag recipients are compared by their public 4-byte tag with the
// user's keys and contacts ("Probably for: …"). It never calls a plugin.
func (s *CryptoService) Inspect(path string) (InspectResult, error) {
	rep, err := inspect.InspectFile(path)
	if err != nil {
		return InspectResult{}, wrap(err)
	}
	out := InspectResult{Path: path, Name: filepath.Base(path), Dir: filepath.Dir(path),
		Version: rep.Version, Postquantum: rep.Postquantum, Armor: rep.Armor, StanzaTypes: rep.StanzaTypes,
		Sizes: InspectSizes(rep.Sizes), Types: rep.Types, Passphrase: rep.Passphrase, WorkFactor: rep.WorkFactor,
		WorkFactorTooHigh: rep.WorkFactorTooHigh, Recipients: rep.Recipients, Matches: []inspect.Match{}}
	if fi, err := os.Stat(path); err == nil {
		out.Size = fi.Size()
	}
	var cands []inspect.Candidate
	if ids, err := s.a.vault.Identities(nil, nil); err == nil {
		out.Checked = true
		for _, ni := range ids {
			cands = append(cands, inspect.Candidate{Label: ni.Key.Label, Recipient: ni.Key.Public, Identity: ni.Identity})
		}
	}
	for _, c := range s.a.contacts.Contacts() {
		cands = append(cands, inspect.Candidate{Label: c.Name, Recipient: c.Recipient})
	}
	if m := rep.MatchKeys(cands); m != nil {
		out.Matches = m
	}
	out.HeaderTampered = rep.HeaderTampered
	if b, err := rep.CompatJSON(); err == nil {
		out.JSON = string(b)
	}
	return out, nil
}

// ---- tools --------------------------------------------------------------

// ConvertArmor rewrites an age file as the other encoding (armored ↔
// binary) without decrypting it: the header and payload are copied as they
// are, streamed through a temp file. It returns whether the new file is
// armored.
func (s *CryptoService) ConvertArmor(path, outPath string, overwrite bool) (bool, error) {
	if same, err := sameFile(path, outPath); err != nil || same {
		if err == nil {
			err = crypt.ErrSameFile
		}
		return false, wrap(err)
	}
	in, err := os.Open(path)
	if err != nil {
		return false, wrap(err)
	}
	defer in.Close()
	h, _, err := crypt.ReadHeader(in) // is it an age file at all?
	if err != nil {
		return false, wrap(err)
	}
	if _, err := in.Seek(0, io.SeekStart); err != nil {
		return false, wrap(err)
	}
	out, err := secure.CreateAtomic(outPath, false, overwrite)
	if err != nil {
		return false, wrap(err)
	}
	defer out.Abort()
	if h.Armored {
		_, err = io.Copy(out, armor.NewReader(in))
	} else {
		w := armor.NewWriter(out)
		if _, err = io.Copy(w, in); err == nil {
			err = w.Close()
		}
	}
	if err == nil {
		err = out.Commit()
	}
	return !h.Armored, wrap(err)
}

func sameFile(a, b string) (bool, error) {
	fa, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	fb, err := os.Stat(b)
	if err != nil {
		return false, nil // the output doesn't exist yet
	}
	return os.SameFile(fa, fb), nil
}

// RecipientLine is one line of a recipients file after validation.
type RecipientLine struct {
	Line  int    `json:"line"`
	Text  string `json:"text,omitempty"`
	Kind  string `json:"kind,omitempty"`
	Class string `json:"class,omitempty"`
	Label string `json:"label,omitempty"`
	Error *Error `json:"error,omitempty"` // skipped lines: why
}

// RecipientsReport is the result of "Check a recipients file".
type RecipientsReport struct {
	Lines []RecipientLine `json:"lines"`
	Keys  int             `json:"keys"`
	Class string          `json:"class"` // pq | classic | unknown-plugin | ""
	// Error is the file-level problem: mixed-pq-classic, no keys, secret key inside, …
	Error *Error `json:"error,omitempty"`
}

// CheckRecipientsFile reads a recipients file the way age -R would (and
// the way contacts import does), line by line: which lines are usable keys,
// which were skipped and why, and whether the keys can be mixed. Nothing is
// saved.
func (s *CryptoService) CheckRecipientsFile(path string) (RecipientsReport, error) {
	data, err := readLimited(path, recipients.FileSizeLimit)
	if err != nil {
		return RecipientsReport{}, wrap(err)
	}
	res, err := recipients.ParseFile(data)
	if res == nil {
		return RecipientsReport{}, wrap(err) // too big, not text, a secret key inside
	}
	out := RecipientsReport{Lines: []RecipientLine{}}
	for _, e := range res.Entries {
		out.Lines = append(out.Lines, RecipientLine{Line: e.Line, Text: e.Recipient.Text, Kind: string(e.Recipient.Kind),
			Class: string(e.Recipient.Class()), Label: e.Label})
	}
	for _, sk := range res.Skipped {
		out.Lines = append(out.Lines, RecipientLine{Line: sk.Line, Error: ToError(sk.Reason)})
	}
	rs := res.Recipients()
	out.Keys = len(recipients.Dedupe(rs))
	if m := recipients.CheckMix(recipients.Dedupe(rs)); len(rs) > 0 {
		out.Class = string(m.Class)
		out.Error = ToError(m.Err)
	} else {
		out.Error = ToError(err)
	}
	return out, nil
}

const (
	maxExtract   = 64 << 30 // F-05: default cap on one unpacked folder
	freeReserve  = 1 << 30  // always leave this much free
	minExtractSz = 1 << 20
)

// extractLimit is the most a folder may unpack to: 64 GiB, and never more than
// the free space of dir minus a reserve, so a hostile archive can't fill the disk.
func extractLimit(dir string) int64 {
	limit := int64(maxExtract)
	if free, err := secure.FreeSpace(dir); err == nil {
		f := int64(0)
		if free > freeReserve {
			f = int64(min(free-freeReserve, uint64(maxExtract)))
		}
		limit = max(f, minExtractSz)
	}
	return limit
}
