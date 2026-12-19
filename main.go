// Command agedesk is the AgeDesk desktop app (Wails v2 + Svelte): a GUI for
// age encryption. See docs/ and README.
package main

import (
	"context"
	"embed"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/rafidalhaque/agedesk/internal/app"
	"github.com/rafidalhaque/agedesk/internal/cli"
	"github.com/rafidalhaque/agedesk/internal/plugins"
	"github.com/rafidalhaque/agedesk/internal/secure"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

// version is set at build time: -ldflags "-X main.version=…".
var version = "0.1.0-dev"

func main() {
	// D-010: AGEDEBUG=plugin would copy plugin traffic (file keys, PINs) to
	// stderr. Remove it before anything can start a plugin.
	plugins.SanitizeEnv()
	secure.DisableCoreDumps()
	debug.SetTraceback("none") // F-10: a crash must not print goroutine stacks (they can show argument values)

	// CLI mode (D-058): a subcommand runs without starting any GUI.
	if cli.IsCLI(os.Args[1:]) {
		os.Exit(cli.Run(os.Args[1:], cli.Stdio(version)))
	}

	a, err := app.New(app.Config{Version: version, Args: os.Args[1:]})
	if err != nil {
		fmt.Fprintln(os.Stderr, "AgeDesk can't start:", err)
		os.Exit(1)
	}

	// F-03: SIGTERM/SIGHUP skip Wails' normal shutdown; cancel running jobs so they remove their temp files.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		<-sig
		a.Shutdown()
		time.Sleep(time.Second)
		os.Exit(1)
	}()

	err = wails.Run(&options.App{
		Title:     "AgeDesk",
		Width:     1280,
		Height:    820,
		MinWidth:  960,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets:     assets,
			Middleware: app.SecurityHeaders,
		},
		BackgroundColour: options.NewRGB(0x14, 0x18, 0x1F),
		OnStartup: func(ctx context.Context) {
			a.Startup(app.NewWailsRuntime(ctx))
			app.OnFileDrop(ctx, func(paths []string) { a.OpenPaths(paths, "") })
		},
		OnShutdown: func(context.Context) { a.Shutdown() },
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "io.github.rafidalhaque.agedesk",
			OnSecondInstanceLaunch: func(d options.SecondInstanceData) {
				a.SecondInstance(d.Args, d.WorkingDirectory)
			},
		},
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop:     true,
			DisableWebViewDrop: true,
		},
		Logger:         app.QuietLogger{},
		Bind:           a.Services(),
		ErrorFormatter: app.FormatError,
		// No fraud-detection lookups: the app is fully offline.
		EnableFraudulentWebsiteDetection: false,
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			DisablePinchZoom:     true,
		},
		Linux: &linux.Options{
			ProgramName:         "agedesk",
			WebviewGpuPolicy:    linux.WebviewGpuPolicyOnDemand,
			WindowIsTranslucent: false,
		},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
