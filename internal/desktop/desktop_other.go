//go:build !windows

package desktop

import "errors"

var errUnsupportedPlatform = errors.New("当前平台暂不支持桌面画面获取与键鼠操控（仅支持 Windows）")

// ListScreens is only supported on Windows.
func ListScreens() (ScreenInfo, error) {
	return ScreenInfo{}, errUnsupportedPlatform
}

// CaptureScreen is only supported on Windows.
func CaptureScreen(CaptureOptions) (CaptureResult, error) {
	return CaptureResult{}, errUnsupportedPlatform
}

// ReleaseCaptureBuffers is a no-op on non-Windows platforms.
func ReleaseCaptureBuffers() {}

// MouseAction is only supported on Windows.
func MouseAction(MouseOptions) (MouseResult, error) {
	return MouseResult{}, errUnsupportedPlatform
}

// KeyboardAction is only supported on Windows.
func KeyboardAction(KeyboardOptions) (KeyboardResult, error) {
	return KeyboardResult{}, errUnsupportedPlatform
}
