package app

import "github.com/wailsapp/wails/v2/pkg/logger"

// QuietLogger discards everything. F-02: Wails logs the raw IPC message (every
// call argument, e.g. a passphrase) at ERROR level when a bound method panics
// or its arguments don't parse, and raising the level does not hide ERROR.
type QuietLogger struct{}

var _ logger.Logger = QuietLogger{}

func (QuietLogger) Print(string)   {}
func (QuietLogger) Trace(string)   {}
func (QuietLogger) Debug(string)   {}
func (QuietLogger) Info(string)    {}
func (QuietLogger) Warning(string) {}
func (QuietLogger) Error(string)   {}
func (QuietLogger) Fatal(string)   {}
