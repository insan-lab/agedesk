// Command agedesk-cli is the console build of AgeDesk's command-line mode
// (D-059): the same internal/cli code as `agedesk encrypt|decrypt|…`, without
// the GUI. It is what Windows users run, because the GUI exe has no console.
package main

import (
	"os"
	"runtime/debug"

	"github.com/rafidalhaque/agedesk/internal/cli"
	"github.com/rafidalhaque/agedesk/internal/plugins"
	"github.com/rafidalhaque/agedesk/internal/secure"
)

var version = "0.1.0-dev"

func main() {
	plugins.SanitizeEnv()
	secure.DisableCoreDumps()
	debug.SetTraceback("none")
	args := os.Args[1:]
	if len(args) == 0 {
		args = []string{"--help"}
	}
	os.Exit(cli.Run(args, cli.Stdio(version)))
}
