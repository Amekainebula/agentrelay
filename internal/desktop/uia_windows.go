//go:build windows

package desktop

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	modOle32    = syscall.NewLazyDLL("ole32.dll")
	modOleAut32 = syscall.NewLazyDLL("oleaut32.dll")

	procCoInitializeEx     = modOle32.NewProc("CoInitializeEx")
	procCoUninitialize     = modOle32.NewProc("CoUninitialize")
	procCoCreateInstance   = modOle32.NewProc("CoCreateInstance")
	procSysFreeString      = modOleAut32.NewProc("SysFreeString")
	procEnumWindows        = modUser32.NewProc("EnumWindows")
	procIsWindowVisible    = modUser32.NewProc("IsWindowVisible")
	procIsIconic           = modUser32.NewProc("IsIconic")
	procGetWindowTextW     = modUser32.NewProc("GetWindowTextW")
	procGetClassNameW      = modUser32.NewProc("GetClassNameW")
	procGetWindowRect      = modUser32.NewProc("GetWindowRect")
	procGetForegroundWin   = modUser32.NewProc("GetForegroundWindow")
	procSetForegroundWin   = modUser32.NewProc("SetForegroundWindow")
	procIsWindow           = modUser32.NewProc("IsWindow")
	procGetWindowThreadPID = modUser32.NewProc("GetWindowThreadProcessId")
	procOpenProcess        = modKernel32.NewProc("OpenProcess")
	procCloseHandle        = modKernel32.NewProc("CloseHandle")
	procQueryFullProcNameW = modKernel32.NewProc("QueryFullProcessImageNameW")
)

const (
	coinitMultithreaded       = 0x0
	clsctxInprocServer        = 0x1
	processQueryLimitedInfo   = 0x1000
	uiaDefaultMaxDepth        = 6
	uiaDefaultMaxNodes        = 120
	uiaMaxAllowedNodes        = 300
	uiaMaxAllowedDepth        = 12
)

type comGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// CLSID_CUIAutomation {FF48DBA4-60EF-4201-AA87-54103EEF594E}
var clsidCUIAutomation = comGUID{
	0xFF48DBA4, 0x60EF, 0x4201,
	[8]byte{0xAA, 0x87, 0x54, 0x10, 0x3E, 0xEF, 0x59, 0x4E},
}

// IID_IUIAutomation {30CBE57D-D9D0-452A-AB13-7AC5AC4825EE}
var iidIUIAutomation = comGUID{
	0x30CBE57D, 0xD9D0, 0x452A,
	[8]byte{0xAB, 0x13, 0x7A, 0xC5, 0xAC, 0x48, 0x25, 0xEE},
}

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
	if ref == nil || ref.ImageWidth <= 0 || ref.ImageHeight <= 0 || !ref.CaptureRect.Contains(sx, sy) {
		return 0, 0, false
	}
	ix := int(math.Round(float64(sx-ref.CaptureRect.Left) * float64(ref.ImageWidth-1) / float64(maxInt(1, ref.CaptureRect.Width-1))))
	iy := int(math.Round(float64(sy-ref.CaptureRect.Top) * float64(ref.ImageHeight-1) / float64(maxInt(1, ref.CaptureRect.Height-1))))
	return ix, iy, true
}

var (
	winEnumMu   sync.Mutex
	winEnumList []WindowInfo
	winEnumFG   uintptr
)

func processBaseName(pid uint32) string {
	if pid == 0 {
		return ""
	}
	h, _, _ := procOpenProcess.Call(processQueryLimitedInfo, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer procCloseHandle.Call(h)
	var buf [512]uint16
	sz := uint32(len(buf))
	r, _, _ := procQueryFullProcNameW.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&sz)))
	if r == 0 || sz == 0 {
		return ""
	}
	return filepath.Base(syscall.UTF16ToString(buf[:sz]))
}

var enumWindowsCB = syscall.NewCallback(func(hwnd, lparam uintptr) uintptr {
	vis, _, _ := procIsWindowVisible.Call(hwnd)
	if vis == 0 {
		return 1
	}
	var titleBuf [256]uint16
	tlen, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&titleBuf[0])), uintptr(len(titleBuf)))
	title := strings.TrimSpace(syscall.UTF16ToString(titleBuf[:tlen]))
	if title == "" {
		return 1
	}
	var clsBuf [128]uint16
	clen, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&clsBuf[0])), uintptr(len(clsBuf)))
	cls := syscall.UTF16ToString(clsBuf[:clen])
	if cls == "AgentRelayDesktopBorder" || cls == "AgentRelayDesktopHUD" || cls == "Progman" || cls == "WorkerW" {
		return 1
	}
	var wr winRect
	_, _, _ = procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr)))
	w := int(wr.Right - wr.Left)
	h := int(wr.Bottom - wr.Top)
	iconic, _, _ := procIsIconic.Call(hwnd)
	if iconic == 0 && (w <= 1 || h <= 1) {
		return 1
	}
	var pid uint32
	_, _, _ = procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	winEnumList = append(winEnumList, WindowInfo{
		HWND:       uint64(hwnd),
		Title:      title,
		Class:      cls,
		Process:    processBaseName(pid),
		Foreground: hwnd == winEnumFG,
		Minimized:  iconic != 0,
		Bounds:     Rect{Left: int(wr.Left), Top: int(wr.Top), Width: w, Height: h},
	})
	return 1
})

// ListWindows returns all visible titled top-level windows (foreground first).
func ListWindows() ([]WindowInfo, uint64) {
	ensureDPIAwareness()
	fg, _, _ := procGetForegroundWin.Call()
	winEnumMu.Lock()
	winEnumList = nil
	winEnumFG = fg
	_, _, _ = procEnumWindows.Call(enumWindowsCB, 0)
	list := append([]WindowInfo(nil), winEnumList...)
	winEnumMu.Unlock()

	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Foreground != list[j].Foreground {
			return list[i].Foreground
		}
		if list[i].Minimized != list[j].Minimized {
			return !list[i].Minimized
		}
		return false
	})
	return list, uint64(fg)
}

// COM vtable call helpers (standard IUnknown + UIA vtable layouts verified on Win10/11 amd64).
// IUIAutomation:
//   [0..2] IUnknown (QueryInterface, AddRef, Release)
//   [6] ElementFromHandle(HWND, IUIAutomationElement**)
//   [14] get_ControlViewWalker(IUIAutomationTreeWalker**)
// IUIAutomationTreeWalker:
//   [4] GetFirstChildElement(IUIAutomationElement*, IUIAutomationElement**)
//   [6] GetNextSiblingElement(IUIAutomationElement*, IUIAutomationElement**)
// IUIAutomationElement:
//   [21] get_CurrentControlType(CONTROLTYPEID* int32)
//   [23] get_CurrentName(BSTR*)
//   [28] get_CurrentIsEnabled(BOOL* int32)
//   [29] get_CurrentAutomationId(BSTR*)
//   [30] get_CurrentClassName(BSTR*)
//   [38] get_CurrentIsOffscreen(BOOL* int32)
//   [43] get_CurrentBoundingRectangle(RECT*)
func readPtr(addr uintptr) uintptr {
	var v uintptr
	_, _, _ = procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&v)), addr, unsafe.Sizeof(v))
	return v
}

func comVtbl(obj uintptr, idx uintptr) uintptr {
	vtbl := readPtr(obj)
	return readPtr(vtbl + idx*unsafe.Sizeof(uintptr(0)))
}

func comRelease(obj uintptr) {
	if obj != 0 {
		_, _, _ = syscall.SyscallN(comVtbl(obj, 2), obj)
	}
}

func readAndFreeBSTR(bstr uintptr) string {
	if bstr == 0 {
		return ""
	}
	defer procSysFreeString.Call(bstr)
	var byteLen uint32
	_, _, _ = procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&byteLen)), bstr-4, unsafe.Sizeof(byteLen))
	if byteLen == 0 || byteLen > 1<<20 {
		return ""
	}
	u16 := make([]uint16, byteLen/2)
	_, _, _ = procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&u16[0])), bstr, uintptr(byteLen))
	return strings.TrimSpace(syscall.UTF16ToString(u16))
}

var controlTypeNames = map[int32]string{
	50000: "Button",
	50001: "Calendar",
	50002: "CheckBox",
	50003: "ComboBox",
	50004: "Edit",
	50005: "Hyperlink",
	50006: "Image",
	50007: "ListItem",
	50008: "List",
	50009: "Menu",
	50010: "MenuBar",
	50011: "MenuItem",
	50012: "ProgressBar",
	50013: "RadioButton",
	50014: "ScrollBar",
	50015: "Slider",
	50016: "Spinner",
	50017: "StatusBar",
	50018: "Tab",
	50019: "TabItem",
	50020: "Text",
	50021: "ToolBar",
	50022: "ToolTip",
	50023: "Tree",
	50024: "TreeItem",
	50025: "Custom",
	50026: "Group",
	50027: "Thumb",
	50028: "DataGrid",
	50029: "DataItem",
	50030: "Document",
	50031: "SplitButton",
	50032: "Window",
	50033: "Pane",
	50034: "Header",
	50035: "HeaderItem",
	50036: "Table",
	50037: "TitleBar",
	50038: "Separator",
}

func isInteractiveControlType(ct int32) bool {
	switch ct {
	case 50000, 50002, 50003, 50004, 50005, 50007, 50011, 50013, 50015, 50019, 50024, 50031:
		return true
	default:
		return false
	}
}

func readUIAElement(elem uintptr, depth int, ref *CaptureResult) (UIElement, bool) {
	var offscreen int32
	hr, _, _ := syscall.SyscallN(comVtbl(elem, 38), elem, uintptr(unsafe.Pointer(&offscreen)))
	if hr == 0 && offscreen != 0 {
		return UIElement{}, false
	}

	var wr winRect
	hr, _, _ = syscall.SyscallN(comVtbl(elem, 43), elem, uintptr(unsafe.Pointer(&wr)))
	if hr != 0 {
		return UIElement{}, false
	}
	w := int(wr.Right - wr.Left)
	h := int(wr.Bottom - wr.Top)
	if w <= 1 || h <= 1 || w > 10000 || h > 10000 {
		return UIElement{}, false
	}

	var ct int32
	_, _, _ = syscall.SyscallN(comVtbl(elem, 21), elem, uintptr(unsafe.Pointer(&ct)))

	var nameBstr, aidBstr, clsBstr uintptr
	_, _, _ = syscall.SyscallN(comVtbl(elem, 23), elem, uintptr(unsafe.Pointer(&nameBstr)))
	_, _, _ = syscall.SyscallN(comVtbl(elem, 29), elem, uintptr(unsafe.Pointer(&aidBstr)))
	_, _, _ = syscall.SyscallN(comVtbl(elem, 30), elem, uintptr(unsafe.Pointer(&clsBstr)))
	name := readAndFreeBSTR(nameBstr)
	aid := readAndFreeBSTR(aidBstr)
	cls := readAndFreeBSTR(clsBstr)

	var enabled int32 = 1
	_, _, _ = syscall.SyscallN(comVtbl(elem, 28), elem, uintptr(unsafe.Pointer(&enabled)))

	// Skip purely structural nameless panes/groups/documents unless interactive.
	if name == "" && aid == "" && !isInteractiveControlType(ct) {
		return UIElement{}, false
	}
	if len([]rune(name)) > 120 {
		name = string([]rune(name)[:120]) + "…"
	}
	ctName := controlTypeNames[ct]
	if ctName == "" {
		ctName = fmt.Sprintf("Control(%d)", ct)
	}

	cx := int(wr.Left) + w/2
	cy := int(wr.Top) + h/2
	out := UIElement{
		ControlType:  ctName,
		Name:         name,
		AutomationID: aid,
		ClassName:    cls,
		Enabled:      enabled != 0,
		Bounds:       Rect{Left: int(wr.Left), Top: int(wr.Top), Width: w, Height: h},
		CenterX:      cx,
		CenterY:      cy,
		Depth:        depth,
	}
	if ix, iy, ok := MapScreenToImage(cx, cy, ref); ok {
		out.ImageX = &ix
		out.ImageY = &iy
	}
	return out, true
}

// InspectUITree returns visible top-level windows and accessible UI Automation controls
// of the foreground (or specified) window.
func InspectUITree(opts UITreeOptions) (UITreeResult, error) {
	ensureDPIAwareness()
	if opts.MaxDepth <= 0 {
		opts.MaxDepth = uiaDefaultMaxDepth
	} else if opts.MaxDepth > uiaMaxAllowedDepth {
		opts.MaxDepth = uiaMaxAllowedDepth
	}
	if opts.MaxElements <= 0 {
		opts.MaxElements = uiaDefaultMaxNodes
	} else if opts.MaxElements > uiaMaxAllowedNodes {
		opts.MaxElements = uiaMaxAllowedNodes
	}
	filter := strings.ToLower(strings.TrimSpace(opts.Filter))

	windows, fg := ListWindows()
	targetHWND := opts.HWND
	if targetHWND == 0 {
		targetHWND = fg
	}
	res := UITreeResult{
		ForegroundHWND: fg,
		TargetHWND:     targetHWND,
		Windows:        windows,
		Elements:       []UIElement{},
	}
	for _, w := range windows {
		if w.HWND == targetHWND {
			res.TargetTitle = w.Title
			break
		}
	}
	if targetHWND == 0 {
		return res, nil
	}

	// Run COM UIA traversal on a locked OS thread to keep COM apartment affinity clean.
	type uiaOut struct {
		elems     []UIElement
		truncated bool
	}
	done := make(chan uiaOut, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		hrInit, _, _ := procCoInitializeEx.Call(0, coinitMultithreaded)
		if hrInit == 0 || hrInit == 1 {
			defer procCoUninitialize.Call()
		}

		var uia uintptr
		hr, _, _ := procCoCreateInstance.Call(
			uintptr(unsafe.Pointer(&clsidCUIAutomation)),
			0,
			clsctxInprocServer,
			uintptr(unsafe.Pointer(&iidIUIAutomation)),
			uintptr(unsafe.Pointer(&uia)),
		)
		if hr != 0 || uia == 0 {
			done <- uiaOut{}
			return
		}
		defer comRelease(uia)

		var root uintptr
		hr, _, _ = syscall.SyscallN(comVtbl(uia, 6), uia, uintptr(targetHWND), uintptr(unsafe.Pointer(&root)))
		if hr != 0 || root == 0 {
			done <- uiaOut{}
			return
		}

		var walker uintptr
		hr, _, _ = syscall.SyscallN(comVtbl(uia, 14), uia, uintptr(unsafe.Pointer(&walker)))
		if hr != 0 || walker == 0 {
			comRelease(root)
			done <- uiaOut{}
			return
		}
		defer comRelease(walker)

		type queueItem struct {
			elem  uintptr
			depth int
		}
		queue := []queueItem{{elem: root, depth: 0}}
		visited := 0
		const maxVisited = 1200
		var collected []UIElement
		truncated := false

		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			visited++

			if cur.depth > 0 {
				if el, ok := readUIAElement(cur.elem, cur.depth, opts.RefCapture); ok {
					matched := filter == "" ||
						strings.Contains(strings.ToLower(el.Name), filter) ||
						strings.Contains(strings.ToLower(el.AutomationID), filter) ||
						strings.Contains(strings.ToLower(el.ControlType), filter)
					if matched {
						collected = append(collected, el)
						if len(collected) >= opts.MaxElements {
							truncated = true
							comRelease(cur.elem)
							break
						}
					}
				}
			}

			if cur.depth < opts.MaxDepth && visited < maxVisited {
				var child uintptr
				hrC, _, _ := syscall.SyscallN(comVtbl(walker, 4), walker, cur.elem, uintptr(unsafe.Pointer(&child)))
				for hrC == 0 && child != 0 {
					queue = append(queue, queueItem{elem: child, depth: cur.depth + 1})
					var next uintptr
					hrC, _, _ = syscall.SyscallN(comVtbl(walker, 6), walker, child, uintptr(unsafe.Pointer(&next)))
					child = next
					if len(queue)+visited >= maxVisited {
						truncated = true
						if child != 0 {
							comRelease(child)
						}
						break
					}
				}
			}
			comRelease(cur.elem)
		}
		// Release any remaining queued COM pointers cleanly.
		for _, rem := range queue {
			comRelease(rem.elem)
		}
		done <- uiaOut{elems: collected, truncated: truncated}
	}()

	out := <-done
	if out.elems != nil {
		res.Elements = out.elems
	}
	res.Truncated = out.truncated
	return res, nil
}

// FocusWindow restores (if minimized) and brings the given window handle to the foreground.
func FocusWindow(hwnd uint64) error {
	if hwnd == 0 {
		return fmt.Errorf("无效的窗口句柄 0")
	}
	h := uintptr(hwnd)
	if ok, _, _ := procIsWindow.Call(h); ok == 0 {
		return fmt.Errorf("窗口句柄 %d 不存在或已关闭", hwnd)
	}
	const swRestore = 9
	if iconic, _, _ := procIsIconic.Call(h); iconic != 0 {
		_, _, _ = procShowWindow.Call(h, swRestore)
	}
	_, _, _ = procSetForegroundWin.Call(h)
	return nil
}
