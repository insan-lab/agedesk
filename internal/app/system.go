package app

import (
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/rafidalhaque/agedesk/internal/crypt"
)

// SystemService has app-wide calls: version info, file dialogs, launch
// paths.
type SystemService struct{ a *App }

// Info is shown in the sidebar badge and Settings → About.
type Info struct {
	Version    string `json:"version"`
	AgeVersion string `json:"ageVersion"`
	OS         string `json:"os"`
	DataDir    string `json:"dataDir"`
	// Network is always "none" until the GitHub fetch ships (OQ-29).
	Network string `json:"network"`
}

// AgeVersion returns the linked filippo.io/age version (e.g. "v1.4.0").
func AgeVersion() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, d := range bi.Deps {
			if d.Path == "filippo.io/age" {
				if d.Replace != nil {
					return d.Replace.Version
				}
				return d.Version
			}
		}
	}
	return "v1.4.0"
}

// Info returns version and environment details.
func (s *SystemService) Info() Info {
	v := s.a.cfg.Version
	if v == "" {
		v = "dev"
	}
	return Info{Version: v, AgeVersion: AgeVersion(), OS: runtime.GOOS, DataDir: s.a.dataDir, Network: "none"}
}

// TakeOpenPaths returns and forgets the file paths AgeDesk was started
// with, or that were dropped / passed by a second instance (M4/M5).
func (s *SystemService) TakeOpenPaths() []string {
	s.a.mu.Lock()
	defer s.a.mu.Unlock()
	p := s.a.pending
	s.a.pending = nil
	return p
}

// TakeOpenMode returns and forgets the page the launch asked for with
// --encrypt / --decrypt: "encrypt", "decrypt" or "" (route by content).
func (s *SystemService) TakeOpenMode() string {
	s.a.mu.Lock()
	defer s.a.mu.Unlock()
	m := s.a.pendingMode
	s.a.pendingMode = ""
	return m
}

// PathInfo classifies a path for the Home drop zone (D-012: by content).
type PathInfo struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	IsDir bool   `json:"isDir"`
	IsAge bool   `json:"isAge"`
	Error string `json:"error,omitempty"` // error kind if it can't be read
}

// ClassifyPaths tells which paths are age files (to unlock) and which are
// anything else (to lock), by content, not extension.
func (s *SystemService) ClassifyPaths(paths []string) []PathInfo {
	out := make([]PathInfo, 0, len(paths))
	for _, p := range paths {
		pi := PathInfo{Path: p, Name: filepath.Base(p)}
		fi, err := os.Stat(p)
		if err != nil {
			pi.Error = ToError(err).Kind
			out = append(out, pi)
			continue
		}
		pi.IsDir = fi.IsDir()
		if !pi.IsDir {
			if f, err := os.Open(p); err == nil {
				buf := make([]byte, 2048)
				n, _ := f.Read(buf)
				f.Close()
				pi.IsAge = crypt.LooksLikeAge(buf[:n])
			}
		}
		out = append(out, pi)
	}
	return out
}

// OpenFileDialog shows a native open dialog ("" if cancelled).
func (s *SystemService) OpenFileDialog(d FileDialog) (string, error) {
	p, err := s.a.runtime().OpenFile(d)
	return p, wrap(err)
}

// OpenFilesDialog shows a native multi-select open dialog.
func (s *SystemService) OpenFilesDialog(d FileDialog) ([]string, error) {
	p, err := s.a.runtime().OpenFiles(d)
	return p, wrap(err)
}

// OpenDirDialog shows a native folder picker.
func (s *SystemService) OpenDirDialog(d FileDialog) (string, error) {
	p, err := s.a.runtime().OpenDir(d)
	return p, wrap(err)
}

// SaveFileDialog shows a native save dialog ("" if cancelled).
func (s *SystemService) SaveFileDialog(d FileDialog) (string, error) {
	if d.DefaultDir == "" {
		d.DefaultDir = DesktopDir()
	}
	p, err := s.a.runtime().SaveFile(d)
	return p, wrap(err)
}

// DesktopDir is the default folder for "Save as .txt…" (E-25), falling
// back to the home folder.
func DesktopDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	if runtime.GOOS == "linux" {
		if b, err := os.ReadFile(filepath.Join(home, ".config", "user-dirs.dirs")); err == nil {
			for _, l := range strings.Split(string(b), "\n") {
				if v, ok := strings.CutPrefix(l, "XDG_DESKTOP_DIR="); ok {
					v = strings.Trim(v, `"`)
					v = strings.Replace(v, "$HOME", home, 1)
					if fi, err := os.Stat(v); err == nil && fi.IsDir() {
						return v
					}
				}
			}
		}
	}
	d := filepath.Join(home, "Desktop")
	if fi, err := os.Stat(d); err == nil && fi.IsDir() {
		return d
	}
	return home
}
