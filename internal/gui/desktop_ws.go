package gui

import (
	"net/http"

	"agentrelay/internal/controller"
)

func (a *App) cancelDesktopStream() {
	if a.desktopStream != nil {
		a.desktopStream.Cancel()
	}
}

func (a *App) handleDesktopWS(w http.ResponseWriter, r *http.Request) {
	if a.desktopStream == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "desktop stream unavailable"})
		return
	}
	a.desktopStream.ServeWS(w, r, a.ctrlClient)
}

// Keep thin type aliases/helpers used by gui package tests.
type desktopStreamConfig = controller.DesktopStreamConfig
type desktopInputItem = controller.DesktopInputItem
type desktopInputQueue = controller.DesktopInputQueue

func newDesktopInputQueue() *desktopInputQueue { return controller.NewDesktopInputQueue() }
func normalizeDesktopStreamConfig(cfg desktopStreamConfig) desktopStreamConfig {
	return controller.NormalizeDesktopStreamConfig(cfg)
}
func classifyDesktopError(err error) string { return controller.ClassifyDesktopError(err) }
