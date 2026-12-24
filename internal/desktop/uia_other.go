//go:build !windows

package desktop

// WindowInfo describes one visible top-level window on the desktop.
type WindowInfo struct {
	HWND       uint64 `json:"hwnd"`
	Title      string `json:"title"`
	Class      string `json:"class,omitempty"`
	Process    string `json:"process,omitempty"`
	Foreground bool   `json:"foreground,omitempty"`
	Minimized  bool   `json:"minimized,omitempty"`
	Bounds     Rect   `json:"bounds"`
}

// UIElement describes one accessible UI control.
type UIElement struct {
	ControlType  string `json:"control_type"`
	Name         string `json:"name,omitempty"`
	AutomationID string `json:"automation_id,omitempty"`
	ClassName    string `json:"class_name,omitempty"`
	Enabled      bool   `json:"enabled"`
	Bounds       Rect   `json:"bounds"`
	CenterX      int    `json:"center_x"`
	CenterY      int    `json:"center_y"`
	ImageX       *int   `json:"image_x,omitempty"`
	ImageY       *int   `json:"image_y,omitempty"`
	Depth        int    `json:"depth"`
}

// UITreeOptions configures window & UI inspection.
type UITreeOptions struct {
	HWND        uint64
	MaxDepth    int
	MaxElements int
	Filter      string
	RefCapture  *CaptureResult
}

// UITreeResult returns visible windows and accessible controls.
type UITreeResult struct {
	ForegroundHWND uint64       `json:"foreground_hwnd"`
	TargetHWND     uint64       `json:"target_hwnd"`
	TargetTitle    string       `json:"target_title,omitempty"`
	Windows        []WindowInfo `json:"windows"`
	Elements       []UIElement  `json:"elements"`
	Truncated      bool         `json:"truncated,omitempty"`
}

// InspectUITree is only supported on Windows.
func InspectUITree(UITreeOptions) (UITreeResult, error) {
	return UITreeResult{}, errUnsupportedPlatform
}

// FocusWindow is only supported on Windows.
func FocusWindow(uint64) error {
	return errUnsupportedPlatform
}
