//go:build !windows

package desktop

import "errors"

var errUnsupportedUIA = errors.New("当前平台暂不支持 UI 控件树与窗口切换（仅支持 Windows）")

// InspectUITree is only supported on Windows.
func InspectUITree(UITreeOptions) (UITreeResult, error) {
	return UITreeResult{}, errUnsupportedUIA
}

// FocusWindow is only supported on Windows.
func FocusWindow(uint64) error {
	return errUnsupportedUIA
}
