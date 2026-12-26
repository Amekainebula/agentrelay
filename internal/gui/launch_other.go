//go:build !windows

package gui

import (
	"os/exec"
	"runtime"
)

func setIMEASCII(bool) {}

func winSetCaptureProtected(bool) {}

func winHideToTrayIfAvailable() {}

func winRequireLocalPhysicalInput() error { return nil }

func activateExisting(bool) bool                { return false }
func setMinimizeTray(bool)                      {}
func saveLaunchSettings(_, next Settings) error { return saveSettings(next) }
func runNativeWindow(url string, _ <-chan struct{}, _ func(), _ bool) bool {
	switch runtime.GOOS {
	case "darwin":
		_ = exec.Command("open", url).Start()
	default:
		_ = exec.Command("xdg-open", url).Start()
	}
	return false
}
