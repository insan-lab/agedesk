package app

import (
	"github.com/rafidalhaque/agedesk/internal/plugins"
)

// PluginsService lists age-plugin-* binaries, manages their approval
// (OQ-14) and answers plugin prompts. Prompts arrive as plugin:prompt
// events (plugins.Prompt: never secret); answers come back via Respond.
// M4 passes Bridge().ClientUI() to plugin identities/recipients.
type PluginsService struct{ a *App }

// PluginDTO is one detected plugin with its trust state.
type PluginDTO struct {
	Name     string   `json:"name"`
	Path     string   `json:"path"`
	SHA256   string   `json:"sha256"`
	Shadowed []string `json:"shadowed"`
	// Trust is "approved", "unknown" (never approved), "changed" or
	// "missing" (not installed; only in ImportResult).
	Trust      string `json:"trust"`
	ApprovedMs int64  `json:"approvedMs,omitempty"`
}

// List finds plugins on PATH (Settings → Hardware & plugins). Name, path
// and SHA-256 only: AgeDesk never runs a plugin to ask its version (E-13).
func (s *PluginsService) List() ([]PluginDTO, error) {
	ps, err := plugins.Discover()
	if err != nil {
		return nil, wrap(err)
	}
	out := make([]PluginDTO, 0, len(ps))
	for _, p := range ps {
		d := PluginDTO{Name: p.Name, Path: p.Path, SHA256: p.SHA256, Shadowed: nonNil(p.Shadowed),
			Trust: string(s.a.trust.Status(p))}
		if e, ok := s.a.trust.Entry(p.Name); ok && d.Trust == string(plugins.TrustApproved) {
			d.ApprovedMs = e.ApprovedAt.UnixMilli()
		}
		out = append(out, d)
	}
	return out, nil
}

// needsApproval appends name to list unless it's already there or the
// plugin binary on PATH is approved. A plugin that isn't installed is
// reported with Trust "missing".
func (s *PluginsService) needsApproval(list []PluginDTO, name string) []PluginDTO {
	for _, p := range list {
		if p.Name == name {
			return list
		}
	}
	p, err := plugins.Resolve(name)
	if err != nil {
		return append(list, PluginDTO{Name: name, Shadowed: []string{}, Trust: TrustMissing})
	}
	st := s.a.trust.Status(p)
	if st == plugins.TrustApproved {
		return list
	}
	return append(list, PluginDTO{Name: p.Name, Path: p.Path, SHA256: p.SHA256, Shadowed: nonNil(p.Shadowed), Trust: string(st)})
}

// TrustMissing is PluginDTO.Trust for a plugin that isn't on PATH.
const TrustMissing = "missing"

// Approve records the user's approval of the plugin binary currently on
// PATH under name. sha256 must be the hash the user was shown, so a binary
// swapped while the dialog was open isn't approved.
func (s *PluginsService) Approve(name, sha256 string) error {
	p, err := plugins.Resolve(name)
	if err != nil {
		return wrap(err)
	}
	if p.SHA256 != sha256 {
		return wrap(&plugins.PluginTrustError{Plugin: p, Status: plugins.TrustChanged})
	}
	return wrap(s.a.trust.Approve(p))
}

// Revoke removes an approval.
func (s *PluginsService) Revoke(name string) error { return wrap(s.a.trust.Revoke(name)) }

// PromptAnswer answers a plugin prompt. Value (a PIN) is passed to the
// plugin and not kept.
type PromptAnswer struct {
	Value  string `json:"value"`
	Yes    bool   `json:"yes"`
	Cancel bool   `json:"cancel"`
}

// Respond delivers the answer to prompt id.
func (s *PluginsService) Respond(id uint64, ans PromptAnswer) error {
	return wrap(s.a.bridge.Respond(id, plugins.Response{Value: ans.Value, Yes: ans.Yes, Cancel: ans.Cancel}))
}

// Cancel cancels prompt id (dialog closed / Esc).
func (s *PluginsService) Cancel(id uint64) error { return wrap(s.a.bridge.Cancel(id)) }

// CancelAll cancels every pending prompt (Cancel on the progress dialog).
func (s *PluginsService) CancelAll() { s.a.bridge.CancelAll() }

// Bridge returns the plugin.ClientUI bridge for M4's encrypt/decrypt.
func (a *App) Bridge() *plugins.Bridge { return a.bridge }
