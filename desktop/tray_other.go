//go:build !windows

package main

type trayCallbacks struct {
	onOpen           func()
	onSync           func()
	canSync          func() bool
	onQuit           func()
	onSystemShutdown func()
}

type trayController struct{}

func (t *trayController) HWND() uintptr { return 0 }
func (t *trayController) Stop()         {}

func startSystemTray(_ trayCallbacks) (*trayController, error) {
	return &trayController{}, nil
}

func bringProcessMainWindowToFront(_ uintptr) {}

func allowAnyForegroundWindow() {}
