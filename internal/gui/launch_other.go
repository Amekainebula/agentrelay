//go:build !windows

package gui

import (
	"os/exec"
	"runtime"
)

func setIMEASCII(bool) {}

func runNativeWindow(url string, _ <-chan struct{}, _ func()) bool {
	switch runtime.GOOS {
	case "darwin":
		_ = exec.Command("open", url).Start()
	default:
		_ = exec.Command("xdg-open", url).Start()
	}
	return false
}
