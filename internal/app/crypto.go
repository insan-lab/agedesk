package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"filippo.io/age"
	"github.com/rafidalhaque/agedesk/internal/crypt"
	"github.com/rafidalhaque/agedesk/internal/pack"
	"github.com/rafidalhaque/agedesk/internal/passgen"
	"github.com/rafidalhaque/agedesk/internal/recipients"
	"github.com/rafidalhaque/agedesk/internal/secure"
	"github.com/rafidalhaque/agedesk/internal/vault"
)

// Errors specific to the encrypt services (kinds in errors.go).
var (
	errClassicBlocked  = errors.New("the PQ policy doesn't allow locking for classic keys")
	errClassicConfirm  = errors.New("locking for a classic key needs a confirmation")
	errDeleteNeedsMe   = errors.New("deleting originals needs \"include myself\"")
	errVerifyFailed    = errors.New("the locked copy could not be checked")
	errNotAllPacked    = errors.New("some items in the folder were not locked")
	errOutputNotFolder = errors.New("the output folder doesn't exist")
)

// CryptoService is Encrypt / EncryptText (M4-A), and Decrypt / Inspect
// (M4-B, decrypt.go). Long work runs as a job: Start* returns an id at once and
// the progress arrives as job:progress, job:done and job:error events.
type CryptoService struct {
	a    *App
	mu   sync.Mutex
	jobs map[string]context.CancelFunc
	seq  int
}

// RecipientSel is who can open a locked file: contacts, groups, pasted
// public keys, and "include myself". It is exclusive with a passphrase.
type RecipientSel struct {
	Contacts      []string `json:"contacts"`
	Groups        []string `json:"groups"`
	Keys          []string `json:"keys"`
	IncludeMyself bool     `json:"includeMyself"`
}

// CheckItem is one entry of the selection after resolving it.
type CheckItem struct {
	// Ref is "c:<id>", "g:<id>", "k:<n>" (pasted key n) or "me".
	Ref   string `json:"ref"`
	Kind  string `json:"kind"` // contact | group | key | me
	Name  string `json:"name,omitempty"`
	Text  string `json:"text,omitempty"` // pasted keys only
	Class string `json:"class"`          // pq | classic | unknown-plugin | ""
	Keys  int    `json:"keys"`
}

// RecipientsCheck is the live result for the picker: counts, the mixing
// rule with the entries to blame, the PQ policy and plugin approvals.
type RecipientsCheck struct {
	// Keys is the number of unique keys after removing duplicates (E-05).
	Keys  int         `json:"keys"`
	Class string      `json:"class"` // pq | classic | unknown-plugin | ""
	Items []CheckItem `json:"items"`
	// Offenders are the refs of the classic entries when PQ and classic meet.
	Offenders []string `json:"offenders"`
	// Tags counts age1tag1/age1tagpq1 recipients (OQ-21 note).
	Tags int `json:"tags"`
	// Plugins lists plugins that need approval (or aren't installed).
	Plugins []PluginDTO `json:"plugins"`
	// NeedsClassicConfirm: Simple mode + classic keys + policy allow-insecure (OQ-09).
	NeedsClassicConfirm bool `json:"needsClassicConfirm"`
	// Error is the first problem: mixed-pq-classic, no-recipients, …
	Error *Error `json:"error,omitempty"`
}

type resolved struct {
	items []CheckItem
	rs    []*recipients.Recipient // de-duplicated, with "me" if requested and possible
	mix   recipients.MixReport
	meErr error
}

// resolve turns a selection into keys. Hard failures (unknown contact,
// invalid key) are returned as err; mixing problems stay in res.mix.
func (s *CryptoService) resolve(sel RecipientSel) (*resolved, error) {
	res := &resolved{}
	var all []*recipients.Recipient
	add := func(it CheckItem, rs []*recipients.Recipient) {
		rs = recipients.Dedupe(rs)
		it.Keys = len(rs)
		if len(rs) > 0 {
			it.Class = string(recipients.CheckMix(rs).Class)
		}
		res.items = append(res.items, it)
		all = append(all, rs...)
	}
	for _, id := range sel.Contacts {
		c, err := s.a.contacts.Contact(id)
		if err != nil {
			return nil, err
		}
		r, err := c.Parsed()
		if err != nil {
			return nil, err
		}
		add(CheckItem{Ref: "c:" + id, Kind: "contact", Name: c.Name}, []*recipients.Recipient{r})
	}
	for _, id := range sel.Groups {
		items, err := s.a.contacts.GroupRecipients(id)
		if err != nil {
			return nil, err
		}
		name := id
		for _, g := range s.a.contacts.Groups() {
			if g.ID == id {
				name = g.Name
			}
		}
		rs := make([]*recipients.Recipient, len(items))
		for i, it := range items {
			rs[i] = it.Recipient
		}
		add(CheckItem{Ref: "g:" + id, Kind: "group", Name: name}, rs)
	}
	for i, k := range sel.Keys {
		r, err := recipients.ParseLenient(k)
		if err != nil {
			return nil, err
		}
		add(CheckItem{Ref: "k:" + strconv.Itoa(i), Kind: "key", Text: r.Text}, []*recipients.Recipient{r})
	}
	all = recipients.Dedupe(all)
	res.mix = recipients.CheckMix(all)
	if sel.IncludeMyself {
		mine, err := s.a.vault.MyRecipients()
		switch {
		case err != nil:
			res.meErr = err
		case res.mix.Err != nil && !errors.Is(res.mix.Err, recipients.ErrNoRecipients):
			// Fix the selection first; "me" would only add noise.
		default:
			out, added, err := recipients.IncludeMyself(all, mine)
			if err != nil {
				res.meErr = err
			} else {
				all = out
				if added != nil {
					d := CheckItem{Ref: "me", Kind: "me", Keys: 1, Class: string(added.Class())}
					res.items = append(res.items, d)
				}
				res.mix = recipients.CheckMix(all)
			}
		}
	}
	res.rs = all
	return res, nil
}

// problem is the first thing wrong with the selection (nil = fine).
func (res *resolved) problem() error {
	if res.mix.Err != nil {
		return noRecipients(res.mix.Err)
	}
	return res.meErr
}

func noRecipients(err error) error {
	if errors.Is(err, recipients.ErrNoRecipients) {
		return crypt.ErrNoRecipients // "Nobody was chosen", not "No public keys were found"
	}
	return err
}

// CheckRecipients explains a selection before anything starts (the mixing
// warning, the "N keys can open these files" count, the PQ badge). It never
// fails: problems are in the result.
func (s *CryptoService) CheckRecipients(sel RecipientSel) RecipientsCheck {
	out := RecipientsCheck{Items: []CheckItem{}, Offenders: []string{}, Plugins: []PluginDTO{}}
	res, err := s.resolve(sel)
	if err != nil {
		out.Error = ToError(err)
		return out
	}
	out.Items = append(out.Items, res.items...)
	out.Keys = len(res.rs)
	out.Class = string(res.mix.Class)
	if len(res.rs) == 0 {
		out.Class = ""
	}
	if err := res.problem(); err != nil {
		out.Error = ToError(err)
	}
	if errors.Is(res.mix.Err, recipients.ErrMixedPQClassic) {
		for _, it := range res.items {
			if it.Class == string(recipients.ClassClassic) {
				out.Offenders = append(out.Offenders, it.Ref)
			}
		}
	}
	for _, r := range res.rs {
		switch r.Kind {
		case recipients.KindTag, recipients.KindTagPQ:
			out.Tags++
		case recipients.KindPlugin:
			out.Plugins = s.a.Plugins.needsApproval(out.Plugins, r.Plugin)
		}
	}
	out.NeedsClassicConfirm = res.mix.Class == recipients.ClassClassic && s.a.settings.get().Mode == "simple" &&
		s.a.settings.get().PQPolicy == "allow-insecure"
	return out
}

// PlanItem is one input with the output it will get (the file list rows).
type PlanItem struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	IsDir   bool   `json:"isDir"`
	Size    int64  `json:"size"` // bytes (all files for a folder)
	Files   int    `json:"files,omitempty"`
	Output  string `json:"output"`
	OutName string `json:"outName"`
	// Renamed: the natural name was taken, a free one was chosen (OQ-20).
	Renamed bool `json:"renamed"`
	// Replaces: Overwrite is on and the output exists (the UI confirms, OQ-30).
	Replaces bool   `json:"replaces"`
	Error    *Error `json:"error,omitempty"`
}

func packFormat(s string) (pack.Format, error) {
	switch s {
	case "", "tar":
		return pack.FormatTar, nil
	case "zip":
		return pack.FormatZip, nil
	}
	return 0, errInvalidSetting
}

// Plan names the outputs for paths: "name.ext.age" next to the original (or
// in outDir), a folder becomes "folder.tar.age" (or .zip.age). Names that
// are taken get "(2)" unless overwrite is set. Nothing is written.
func (s *CryptoService) Plan(paths []string, outDir, packFmt string, overwrite bool) ([]PlanItem, error) {
	f, err := packFormat(packFmt)
	if err != nil {
		return nil, wrap(err)
	}
	if outDir != "" {
		if fi, err := os.Stat(outDir); err != nil || !fi.IsDir() {
			return nil, wrap(errOutputNotFolder)
		}
	}
	return plan(paths, outDir, f, overwrite), nil
}

func plan(paths []string, outDir string, f pack.Format, overwrite bool) []PlanItem {
	out := make([]PlanItem, 0, len(paths))
	used := map[string]bool{} // outputs chosen in this batch
	inputs := map[string]bool{}
	for _, p := range paths {
		inputs[filepath.Clean(p)] = true
	}
	for _, p := range paths {
		it := PlanItem{Path: p, Name: filepath.Base(p)}
		fi, err := os.Stat(p)
		if err != nil {
			it.Error = ToError(err)
			out = append(out, it)
			continue
		}
		dir := outDir
		if dir == "" {
			dir = filepath.Dir(p)
		}
		var base string
		if it.IsDir = fi.IsDir(); it.IsDir {
			n, total, err := pack.Scan(p)
			if err != nil {
				it.Error = ToError(err)
				out = append(out, it)
				continue
			}
			it.Files, it.Size = n, total
			base = crypt.EncryptedName(pack.ArchiveName(p, f))
		} else if fi.Mode().IsRegular() {
			it.Size = fi.Size()
			base = crypt.EncryptedName(filepath.Base(p))
		} else {
			it.Error = ToError(fs.ErrInvalid)
			out = append(out, it)
			continue
		}
		want := filepath.Join(dir, filepath.Base(base))
		it.Output = want
		if overwrite {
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

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// EncryptRequest starts a job for files and folders.
type EncryptRequest struct {
	Paths      []string     `json:"paths"`
	Recipients RecipientSel `json:"recipients"`
	// Passphrase selects passphrase mode (exclusive with Recipients).
	Passphrase string `json:"passphrase"`
	WorkFactor int    `json:"workFactor"` // Advanced; 0 = default
	Armor      bool   `json:"armor"`
	// OutDir "" = next to the originals.
	OutDir string `json:"outDir"`
	Pack   string `json:"pack"` // "" / "tar" / "zip" (Advanced)
	// Overwrite replaces existing outputs (Advanced; still temp file + rename, OQ-30).
	Overwrite bool `json:"overwrite"`
	// DeleteOriginal removes each original after the new file was decrypted
	// and authenticated with one of my keys (needs IncludeMyself, OQ-16).
	DeleteOriginal bool `json:"deleteOriginal"`
	// AcceptClassic confirms locking for classic keys in Simple mode (OQ-09).
	AcceptClassic bool `json:"acceptClassic"`
}

// prepared is a validated encrypt request.
type prepared struct {
	items      []PlanItem
	recips     []age.Recipient
	opts       crypt.Options
	format     pack.Format
	overwrite  bool
	del        bool
	protection string
	keyTexts   map[string]bool // my recipients used to verify
}

func (s *CryptoService) prepare(req EncryptRequest, needPaths bool) (*prepared, *resolved, error) {
	set := s.a.settings.get()
	adv := set.Mode == "advanced"
	f, err := packFormat(req.Pack)
	if err != nil {
		return nil, nil, err
	}
	if (f == pack.FormatZip || req.Overwrite || req.WorkFactor != 0) && !adv {
		return nil, nil, errAdvancedOnly
	}
	p := &prepared{format: f, overwrite: req.Overwrite, del: req.DeleteOriginal,
		opts: crypt.Options{Armor: req.Armor, WorkFactor: req.WorkFactor}}
	sel := req.Recipients
	hasSel := len(sel.Contacts)+len(sel.Groups)+len(sel.Keys) > 0 || sel.IncludeMyself
	var res *resolved
	if req.Passphrase != "" {
		if hasSel {
			return nil, nil, recipients.ErrPassphraseNotAlone
		}
		if !adv && passgen.Estimate(req.Passphrase).Score < MinScore {
			return nil, nil, errWeakPassphrase
		}
		if _, err := crypt.PassphraseRecipient(req.Passphrase, req.WorkFactor); err != nil {
			return nil, nil, err
		}
		if req.DeleteOriginal {
			return nil, nil, errDeleteNeedsMe
		}
		p.opts.Passphrase = req.Passphrase
		p.protection = "passphrase"
	} else {
		if res, err = s.resolve(sel); err != nil {
			return nil, nil, err
		}
		if err := res.problem(); err != nil {
			return nil, nil, err
		}
		switch res.mix.Class {
		case recipients.ClassClassic:
			if set.PQPolicy != "allow-insecure" {
				return nil, nil, errClassicBlocked
			}
			if !adv && !req.AcceptClassic {
				return nil, nil, errClassicConfirm
			}
			p.protection = "classic"
		case recipients.ClassPQ:
			p.protection = "pq"
		default:
			p.protection = "unknown"
		}
		ui := s.a.bridge.ClientUI()
		p.keyTexts = map[string]bool{}
		for _, r := range res.rs {
			if r.Kind == recipients.KindPlugin {
				if _, err := s.a.trust.Require(r.Plugin); err != nil {
					return nil, nil, err
				}
			}
			ar, err := r.AgeRecipient(ui)
			if err != nil {
				return nil, nil, err
			}
			p.recips = append(p.recips, ar)
			p.keyTexts[r.Text] = true
		}
		if err := crypt.CheckRecipients(p.recips); err != nil {
			return nil, nil, err
		}
		if req.DeleteOriginal {
			if !sel.IncludeMyself {
				return nil, nil, errDeleteNeedsMe
			}
			if !s.a.vault.IsUnlocked() {
				return nil, nil, vault.ErrLocked
			}
		}
	}
	if needPaths {
		if len(req.Paths) == 0 {
			return nil, nil, fs.ErrNotExist
		}
		if req.OutDir != "" {
			if fi, err := os.Stat(req.OutDir); err != nil || !fi.IsDir() {
				return nil, nil, errOutputNotFolder
			}
		}
		p.items = plan(req.Paths, req.OutDir, f, req.Overwrite)
		var first *Error
		ok := false
		for _, it := range p.items {
			if it.Error == nil {
				ok = true
			} else if first == nil {
				first = it.Error
			}
		}
		if !ok {
			return nil, nil, first
		}
	}
	return p, res, nil
}

// ---- jobs ---------------------------------------------------------------

// JobProgress is the payload of job:progress.
type JobProgress struct {
	ID    string  `json:"id"`
	Bytes int64   `json:"bytes"`
	Total int64   `json:"total"` // -1 if unknown
	Speed float64 `json:"speed"` // bytes per second (smoothed)
	ETA   int     `json:"eta"`   // seconds, -1 if unknown
	Item  int     `json:"item"`  // 1-based index of the file in progress
	Items int     `json:"items"`
	Name  string  `json:"name"`
}

// JobResult is the outcome for one input.
type JobResult struct {
	Input       string `json:"input"`
	Output      string `json:"output,omitempty"`
	Bytes       int64  `json:"bytes,omitempty"` // size of the output
	Deleted     bool   `json:"deleted,omitempty"`
	Error       *Error `json:"error,omitempty"`
	DeleteError *Error `json:"deleteError,omitempty"` // the copy is fine, the original stayed
	// Decrypt only: what was opened and how.
	Kind        string `json:"kind,omitempty"`        // "file" | "folder"
	Files       int    `json:"files,omitempty"`       // files extracted from a folder
	Skipped     int    `json:"skipped,omitempty"`     // archive entries not extracted (links, devices, unsafe names)
	OpenedWith  string `json:"openedWith,omitempty"`  // key label, or "" for a passphrase
	OpenedClass string `json:"openedClass,omitempty"` // pq | classic | passphrase | unknown
}

// JobDone is the payload of job:done (some items may have failed).
type JobDone struct {
	ID      string      `json:"id"`
	Results []JobResult `json:"results"`
	OK      int         `json:"ok"`
	Failed  int         `json:"failed"`
}

// JobError is the payload of job:error (cancelled, or nothing succeeded).
// Results lists what finished before it stopped.
type JobError struct {
	ID      string      `json:"id"`
	Error   *Error      `json:"error"`
	Results []JobResult `json:"results"`
}

func (s *CryptoService) newJob() (string, context.Context) {
	ctx, cancel := context.WithCancel(s.a.ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.jobs == nil {
		s.jobs = map[string]context.CancelFunc{}
	}
	s.seq++
	id := "job-" + strconv.Itoa(s.seq)
	s.jobs[id] = cancel
	return id, ctx
}

func (s *CryptoService) endJob(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.jobs[id]; c != nil {
		c()
	}
	delete(s.jobs, id)
}

// Cancel stops a running job; its partial output is removed. Unknown ids are
// ignored (the job may just have finished).
func (s *CryptoService) Cancel(id string) {
	s.mu.Lock()
	c := s.jobs[id]
	s.mu.Unlock()
	if c != nil {
		c()
	}
	s.a.bridge.CancelAll() // a plugin prompt may be what it's waiting on
}

// rateMeter smooths the transfer speed (pure, unit-tested).
type rateMeter struct {
	lastT time.Time
	lastB int64
	speed float64
}

// add records that b bytes are done at now and returns the smoothed speed.
func (r *rateMeter) add(now time.Time, b int64) float64 {
	if r.lastT.IsZero() {
		r.lastT, r.lastB = now, b
		return 0
	}
	dt := now.Sub(r.lastT).Seconds()
	if dt < 0.25 {
		return r.speed
	}
	inst := float64(b-r.lastB) / dt
	if r.speed == 0 {
		r.speed = inst
	} else {
		r.speed = 0.7*r.speed + 0.3*inst
	}
	r.lastT, r.lastB = now, b
	return r.speed
}

// eta is the seconds left, or -1 when it can't be known.
func eta(total, done int64, speed float64) int {
	if total <= 0 || speed <= 1 || done > total {
		return -1
	}
	return int(float64(total-done)/speed + 0.5)
}

// StartEncrypt validates the request and starts a job (one goroutine; the
// files are processed in order, each into its own output). It returns the
// job id; failures to even start are returned here.
func (s *CryptoService) StartEncrypt(req EncryptRequest) (string, error) {
	p, _, err := s.prepare(req, true)
	if err != nil {
		return "", wrap(err)
	}
	id, ctx := s.newJob()
	go s.runEncrypt(ctx, id, p)
	return id, nil
}

func (s *CryptoService) runEncrypt(ctx context.Context, id string, p *prepared) {
	jobs := make([]jobItem, len(p.items))
	for i, it := range p.items {
		jobs[i] = jobItem{Path: it.Path, Name: it.Name, Size: it.Size, Err: it.Error}
	}
	s.runItems(ctx, id, jobs, p.del, func(i int, report crypt.ProgressFunc) JobResult {
		return s.encryptOne(ctx, p, p.items[i], report)
	})
}

// jobItem is one input of a job (encrypt or decrypt); Err is a problem
// found while planning, reported without running it.
type jobItem struct {
	Path, Name string
	Size       int64
	Err        *Error
}

// runItems runs one(i, report) for every item in order and emits the job
// events (progress, then done or error). touch counts a long job as vault
// activity (OQ-53). Shared by encrypt and decrypt.
func (s *CryptoService) runItems(ctx context.Context, id string, items []jobItem, touch bool,
	one func(i int, report crypt.ProgressFunc) JobResult) {
	defer s.endJob(id)
	rt := s.a.runtime()
	defer func() { // F-10: a panic in a job must not kill the app or print its stack; report a generic failure
		if recover() != nil {
			rt.Emit(EventJobError, JobError{ID: id, Error: &Error{Kind: "unknown"}, Results: []JobResult{}})
		}
	}()
	var total int64
	for _, it := range items {
		if it.Err == nil {
			total += it.Size
		}
	}
	res := JobDone{ID: id, Results: []JobResult{}}
	var rm rateMeter
	var done int64
	var touched time.Time
	n := 0
	for i, it := range items {
		if it.Err != nil {
			res.Results = append(res.Results, JobResult{Input: it.Path, Error: it.Err})
			res.Failed++
			continue
		}
		n++
		base := done
		report := func(d, _ int64) {
			sp := rm.add(time.Now(), base+d)
			rt.Emit(EventJobProgress, JobProgress{ID: id, Bytes: base + d, Total: total, Speed: sp,
				ETA: eta(total, base+d, sp), Item: n, Items: len(items), Name: it.Name})
			if touch && time.Since(touched) > time.Second {
				touched = time.Now()
				s.a.vault.Touch()
			}
		}
		report(0, 0)
		r := one(i, report)
		if ctx.Err() != nil {
			rt.Emit(EventJobError, JobError{ID: id, Error: ToError(context.Canceled), Results: res.Results})
			return
		}
		if r.Error != nil {
			res.Failed++
		} else {
			res.OK++
			done += it.Size
		}
		res.Results = append(res.Results, r)
	}
	if res.OK == 0 {
		rt.Emit(EventJobError, JobError{ID: id, Error: res.Results[0].Error, Results: res.Results})
		return
	}
	s.a.vault.FlushHistory() // best effort: a long batch shouldn't wait for the next lock
	rt.Emit(EventJobDone, res)
}

func (s *CryptoService) encryptOne(ctx context.Context, p *prepared, it PlanItem, report crypt.ProgressFunc) JobResult {
	r := JobResult{Input: it.Path}
	fo := crypt.FileOptions{Options: p.opts, Overwrite: p.overwrite}
	var err error
	var prep *pack.Report
	if it.IsDir {
		po := pack.Options{Format: p.format, Progress: pack.ProgressFunc(report)}
		_, prep, err = pack.EncryptDir(ctx, it.Path, it.Output, p.recips, po, fo)
	} else {
		fo.Total, fo.Progress = it.Size, report
		_, err = crypt.EncryptFile(ctx, it.Path, it.Output, p.recips, fo)
	}
	if err != nil {
		r.Error = ToError(err)
		return r
	}
	r.Output = it.Output
	if fi, err := os.Stat(it.Output); err == nil {
		r.Bytes = fi.Size()
	}
	s.a.vault.AddHistory(vault.HistoryEntry{Action: "encrypt", Name: it.Name, Protection: p.protection})
	if prep != nil {
		r.Skipped = len(prep.Skipped)
	}
	if p.del {
		if err := packedAll(it, prep); err != nil {
			r.DeleteError = ToError(err)
		} else if err := s.verify(ctx, it.Output, p.keyTexts); err != nil {
			r.DeleteError = ToError(err)
		} else if err := removeOriginal(it); err != nil {
			r.DeleteError = ToError(err)
		} else {
			r.Deleted = true
		}
	}
	return r
}

// packedAll refuses "delete original" for a folder unless everything in it went
// into the archive: skipped links/devices or files that appeared meanwhile would
// otherwise be deleted unlocked (F-07).
func packedAll(it PlanItem, rep *pack.Report) error {
	if !it.IsDir {
		return nil
	}
	if rep == nil || len(rep.Skipped) > 0 {
		return errNotAllPacked
	}
	files, dirs := 0, 0
	err := filepath.WalkDir(it.Path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			dirs++
		case d.Type().IsRegular():
			files++
		default:
			return errNotAllPacked
		}
		return nil
	})
	if err != nil {
		return err
	}
	if files != rep.Files || dirs != rep.Dirs {
		return errNotAllPacked
	}
	return nil
}

// verify decrypts the whole output with one of my keys that it was locked
// for: that authenticates every byte (D-013, OQ-16).
func (s *CryptoService) verify(ctx context.Context, out string, keyTexts map[string]bool) error {
	ids, err := s.a.vault.Identities(s.a.bridge.ClientUI(), nil)
	if err != nil {
		return err
	}
	var use []age.Identity
	for _, ni := range ids {
		if keyTexts[ni.Key.Public] {
			use = append(use, ni.Identity)
		}
	}
	if len(use) == 0 {
		return fmt.Errorf("%w: no key of yours was in the list", errVerifyFailed)
	}
	f, err := os.Open(out)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := crypt.Decrypt(ctx, io.Discard, f, use, crypt.DecryptOptions{}); err != nil {
		return fmt.Errorf("%w: %w", errVerifyFailed, err)
	}
	return nil
}

// removeOriginal is a plain delete (no "secure" claim: SSDs, OQ-16).
func removeOriginal(it PlanItem) error {
	if it.IsDir {
		return os.RemoveAll(it.Path)
	}
	return os.Remove(it.Path)
}

// ---- text ---------------------------------------------------------------

// TextRequest is a message to lock.
type TextRequest struct {
	Text          string       `json:"text"`
	Recipients    RecipientSel `json:"recipients"`
	Passphrase    string       `json:"passphrase"`
	WorkFactor    int          `json:"workFactor"`
	AcceptClassic bool         `json:"acceptClassic"`
}

// TextResult is the armored ciphertext (not secret: copying it doesn't
// auto-clear, OQ-31).
type TextResult struct {
	Armored string `json:"armored"`
	Chars   int    `json:"chars"`
	Keys    int    `json:"keys"`
}

// EncryptText locks a message in memory and returns it as armored text.
func (s *CryptoService) EncryptText(req TextRequest) (TextResult, error) {
	if req.Text == "" {
		return TextResult{}, wrap(errEmptyText)
	}
	p, _, err := s.prepare(EncryptRequest{Recipients: req.Recipients, Passphrase: req.Passphrase,
		WorkFactor: req.WorkFactor, AcceptClassic: req.AcceptClassic}, false)
	if err != nil {
		return TextResult{}, wrap(err)
	}
	b := []byte(req.Text)
	defer secure.Zero(b)
	armored, err := crypt.EncryptText(b, p.recips, p.opts)
	if err != nil {
		return TextResult{}, wrap(err)
	}
	s.a.vault.AddHistory(vault.HistoryEntry{Action: "encrypt", Name: "", Protection: p.protection})
	n := len(p.recips)
	if p.opts.Passphrase != "" {
		n = 1
	}
	return TextResult{Armored: armored, Chars: len([]rune(armored)), Keys: n}, nil
}

var errEmptyText = errors.New("there is no text to lock")

// SaveText writes locked text to path (Save as .age). It never replaces an
// existing file unless overwrite is set.
func (s *CryptoService) SaveText(armored, path string, overwrite bool) error {
	if !crypt.LooksLikeAge([]byte(armored)) {
		return wrap(errNotAgeText)
	}
	return wrap(secure.WriteFileAtomic(path, []byte(armored), false, overwrite))
}

var errNotAgeText = errors.New("that isn't locked text")

// RecipientsFile is the result of reading a recipients file (age -R).
type RecipientsFile struct {
	Keys    []string `json:"keys"`
	Skipped int      `json:"skipped"` // lines that weren't usable keys
}

// ReadRecipientsFile reads the public keys of a recipients file for one-off
// use (Advanced "Add file (-R)"); nothing is saved to the address book.
func (s *CryptoService) ReadRecipientsFile(path string) (RecipientsFile, error) {
	data, err := readLimited(path, recipients.FileSizeLimit)
	if err != nil {
		return RecipientsFile{}, wrap(err)
	}
	res, err := recipients.ParseFile(data)
	if err != nil {
		return RecipientsFile{}, wrap(err)
	}
	out := RecipientsFile{Keys: []string{}, Skipped: len(res.Skipped)}
	for _, e := range res.Entries {
		out.Keys = append(out.Keys, e.Recipient.Text)
	}
	return out, nil
}
