//go:build !windows

package desktop

// InspectUITree is only supported on Windows.
func InspectUITree(UITreeOptions) (UITreeResult, error) {
	return UITreeResult{}, errUnsupportedPlatform
}

// FocusWindow is only supported on Windows.
func FocusWindow(uint64) error {
	return errUnsupportedPlatform
}
