// Package plugins discovers age-plugin-* binaries, keeps a trust store of
// approved plugin binaries (OQ-14) and bridges plugin.ClientUI callbacks to
// the GUI (D-007).
package plugins

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// BinaryPrefix is the plugin binary name prefix.
const BinaryPrefix = "age-plugin-"

// Errors.
var (
	ErrNotFound    = errors.New("plugins: plugin not found on PATH")
	ErrInvalidName = errors.New("plugins: invalid plugin name")
)

// SanitizeEnv removes environment variables that would make the age library
// leak secrets: AGEDEBUG=plugin copies the plugin protocol (file keys, PINs)
// to stderr (D-010). Call it at process start, before any plugin runs. It
// reports whether anything was removed.
func SanitizeEnv() bool {
	_, set := os.LookupEnv("AGEDEBUG")
	os.Unsetenv("AGEDEBUG")
	return set
}

// Plugin is a discovered plugin binary.
type Plugin struct {
	// Name is the plugin name (the part after "age-plugin-", without
	// extension), lowercase.
	Name string
	// Path is the absolute path of the binary that would run.
	Path string
	// SHA256 is the hex digest of the binary.
	SHA256 string
	// Shadowed lists later PATH entries with the same name (never run).
	Shadowed []string
}

// ValidName reports whether name is a valid plugin name (age v1.2.1+:
// [A-Za-z0-9+-._]).
func ValidName(name string) bool {
	if name == "" {
		return false
	}
	for _, c := range name {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '+', c == '-', c == '.', c == '_':
		default:
			return false
		}
	}
	return true
}

// HashFile returns the hex SHA-256 of the file at path.
func HashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// executableExts returns the extensions exec.LookPath tries on Windows.
func executableExts() []string {
	if runtime.GOOS != "windows" {
		return []string{""}
	}
	x := os.Getenv("PATHEXT")
	if x == "" {
		return []string{".com", ".exe", ".bat", ".cmd"}
	}
	var exts []string
	for _, e := range strings.Split(strings.ToLower(x), ";") {
		if e == "" {
			continue
		}
		if e[0] != '.' {
			e = "." + e
		}
		exts = append(exts, e)
	}
	return exts
}

// pluginName extracts the plugin name from a directory entry name, or "".
func pluginName(file string) string {
	lower := file
	if runtime.GOOS == "windows" {
		lower = strings.ToLower(file)
	}
	if !strings.HasPrefix(lower, BinaryPrefix) {
		return ""
	}
	rest := file[len(BinaryPrefix):]
	if runtime.GOOS == "windows" {
		ok := false
		for _, e := range executableExts() {
			if strings.HasSuffix(strings.ToLower(rest), e) {
				rest, ok = rest[:len(rest)-len(e)], true
				break
			}
		}
		if !ok {
			return ""
		}
	}
	if !ValidName(rest) {
		return ""
	}
	return strings.ToLower(rest)
}

func isExecutable(fi fs.FileInfo) bool {
	if !fi.Mode().IsRegular() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return fi.Mode().Perm()&0o111 != 0
}

// Discover lists plugins found on $PATH (first match wins, like exec).
func Discover() ([]Plugin, error) {
	return DiscoverIn(filepath.SplitList(os.Getenv("PATH")))
}

// DiscoverIn lists plugins found in dirs, in order. Relative directories are
// ignored (as exec.LookPath does since Go 1.19).
func DiscoverIn(dirs []string) ([]Plugin, error) {
	byName := map[string]*Plugin{}
	var order []string
	for _, dir := range dirs {
		if dir == "" || !filepath.IsAbs(dir) {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := pluginName(e.Name())
			if name == "" {
				continue
			}
			full := filepath.Join(dir, e.Name())
			fi, err := os.Stat(full)
			if err != nil || !isExecutable(fi) {
				continue
			}
			if p, ok := byName[name]; ok {
				p.Shadowed = append(p.Shadowed, full)
				continue
			}
			sum, err := HashFile(full)
			if err != nil {
				continue
			}
			byName[name] = &Plugin{Name: name, Path: full, SHA256: sum}
			order = append(order, name)
		}
	}
	sort.Strings(order)
	out := make([]Plugin, 0, len(order))
	for _, n := range order {
		out = append(out, *byName[n])
	}
	return out, nil
}

// Resolve finds the binary the age library would run for name (it uses
// exec.LookPath("age-plugin-"+name)) and hashes it.
func Resolve(name string) (Plugin, error) {
	if !ValidName(name) {
		return Plugin{}, ErrInvalidName
	}
	path, err := exec.LookPath(BinaryPrefix + name)
	if err != nil {
		return Plugin{}, ErrNotFound
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	sum, err := HashFile(path)
	if err != nil {
		return Plugin{}, err
	}
	return Plugin{Name: strings.ToLower(name), Path: path, SHA256: sum}, nil
}
