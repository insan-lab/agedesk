package app

import (
	"context"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// wailsRuntime implements Runtime on top of the Wails v2 runtime package.
// It is only used inside the real app (it needs the context Wails passes to
// OnStartup), so it has no unit tests.
type wailsRuntime struct{ ctx context.Context }

// NewWailsRuntime returns the production Runtime for the Wails context.
func NewWailsRuntime(ctx context.Context) Runtime { return &wailsRuntime{ctx: ctx} }

func (w *wailsRuntime) Emit(event string, data ...any) { wruntime.EventsEmit(w.ctx, event, data...) }

func (w *wailsRuntime) ClipboardGet() (string, error) { return wruntime.ClipboardGetText(w.ctx) }

func (w *wailsRuntime) ClipboardSet(text string) error {
	return wruntime.ClipboardSetText(w.ctx, text)
}

func filters(fs []FileFilter) []wruntime.FileFilter {
	out := make([]wruntime.FileFilter, len(fs))
	for i, f := range fs {
		out[i] = wruntime.FileFilter{DisplayName: f.Name, Pattern: f.Pattern}
	}
	return out
}

func (w *wailsRuntime) openOpts(d FileDialog) wruntime.OpenDialogOptions {
	return wruntime.OpenDialogOptions{
		Title: d.Title, DefaultDirectory: d.DefaultDir, DefaultFilename: d.DefaultName,
		Filters: filters(d.Filters),
	}
}

func (w *wailsRuntime) OpenFile(d FileDialog) (string, error) {
	return wruntime.OpenFileDialog(w.ctx, w.openOpts(d))
}

func (w *wailsRuntime) OpenFiles(d FileDialog) ([]string, error) {
	return wruntime.OpenMultipleFilesDialog(w.ctx, w.openOpts(d))
}

func (w *wailsRuntime) OpenDir(d FileDialog) (string, error) {
	return wruntime.OpenDirectoryDialog(w.ctx, w.openOpts(d))
}

func (w *wailsRuntime) SaveFile(d FileDialog) (string, error) {
	return wruntime.SaveFileDialog(w.ctx, wruntime.SaveDialogOptions{
		Title: d.Title, DefaultDirectory: d.DefaultDir, DefaultFilename: d.DefaultName,
		Filters: filters(d.Filters), CanCreateDirectories: true,
	})
}

func (w *wailsRuntime) ShowWindow() {
	wruntime.WindowUnminimise(w.ctx)
	wruntime.WindowShow(w.ctx)
}

// OnFileDrop registers the Wails file-drop callback (paths of dropped files).
func OnFileDrop(ctx context.Context, f func(paths []string)) {
	wruntime.OnFileDrop(ctx, func(_, _ int, paths []string) { f(paths) })
}
