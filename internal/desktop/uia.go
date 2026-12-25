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

// UIElement describes one accessible UI Automation control with screen & optional image coordinates.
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

// UITreeOptions configures window & UI Automation inspection.
type UITreeOptions struct {
	HWND        uint64 // optional target window handle (0 = foreground window)
	MaxDepth    int    // BFS depth limit (default 6, max 12)
	MaxElements int    // max UI elements returned (default 120, max 300)
	Filter      string // optional case-insensitive substring filter on name/automation_id/control_type
	RefCapture  *CaptureResult
}

// UITreeResult returns visible windows and accessible controls of the target window.
type UITreeResult struct {
	ForegroundHWND uint64       `json:"foreground_hwnd"`
	TargetHWND     uint64       `json:"target_hwnd"`
	TargetTitle    string       `json:"target_title,omitempty"`
	Windows        []WindowInfo `json:"windows"`
	Elements       []UIElement  `json:"elements"`
	Truncated      bool         `json:"truncated,omitempty"`
}

// MapScreenToImage converts a screen pixel coordinate into the reference screenshot's image coordinates.
func MapScreenToImage(sx, sy int, ref *CaptureResult) (int, int, bool) {
	if ref == nil {
		return 0, 0, false
	}
	return ScreenToImage(sx, sy, ref.CaptureRect, ref.ImageWidth, ref.ImageHeight)
}
