//go:build windows

package desktop

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	procSendInput       = modUser32.NewProc("SendInput")
	procWindowFromPoint = modUser32.NewProc("WindowFromPoint")
	procGetAncestor     = modUser32.NewProc("GetAncestor")
)

const (
	gaRoot      = 2
	gaRootOwner = 3

	errSelfWindowBlocked = "安全拦截：禁止通过远控操作 AgentRelay 自身窗口"
)

func hwndBelongsToSelf(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	selfPID := uint32(os.Getpid())
	check := func(h uintptr) bool {
		if h == 0 {
			return false
		}
		var pid uint32
		_, _, _ = procGetWindowThreadPID.Call(h, uintptr(unsafe.Pointer(&pid)))
		return pid != 0 && pid == selfPID
	}
	if check(hwnd) {
		return true
	}
	if root, _, _ := procGetAncestor.Call(hwnd, gaRoot); check(root) {
		return true
	}
	if owner, _, _ := procGetAncestor.Call(hwnd, gaRootOwner); check(owner) {
		return true
	}
	return false
}

func pointHitsSelfWindow(x, y int) bool {
	var hwnd uintptr
	if unsafe.Sizeof(uintptr(0)) == 8 {
		// Win64 ABI passes 8-byte POINT{X, Y} by value packed into a single 64-bit register.
		packed := uint64(uint32(int32(x))) | (uint64(uint32(int32(y))) << 32)
		hwnd, _, _ = procWindowFromPoint.Call(uintptr(packed))
	} else {
		// Win32 ABI passes POINT{X, Y} as two 32-bit stack arguments.
		hwnd, _, _ = procWindowFromPoint.Call(uintptr(uint32(int32(x))), uintptr(uint32(int32(y))))
	}
	return hwndBelongsToSelf(hwnd)
}

func foregroundIsSelfWindow() bool {
	fg, _, _ := procGetForegroundWin.Call()
	return hwndBelongsToSelf(fg)
}

const (
	inputMouse    = 0
	inputKeyboard = 1

	mouseEventMove        = 0x0001
	mouseEventLeftDown    = 0x0002
	mouseEventLeftUp      = 0x0004
	mouseEventRightDown   = 0x0008
	mouseEventRightUp     = 0x0010
	mouseEventMiddleDown  = 0x0020
	mouseEventMiddleUp    = 0x0040
	mouseEventWheel       = 0x0800
	mouseEventHWheel      = 0x1000
	mouseEventVirtualDesk = 0x4000
	mouseEventAbsolute    = 0x8000

	keyEventExtendedKey = 0x0001
	keyEventKeyUp       = 0x0002
	keyEventUnicode     = 0x0004

	wheelDelta = 120
)

// winInput matches the exact 40-byte Win32 INPUT layout on amd64.
type winInput struct {
	Type  uint32
	_     uint32
	Union [32]byte
}

func makeMouseInput(dx, dy int32, mouseData, flags uint32) winInput {
	var in winInput
	in.Type = inputMouse
	binary.LittleEndian.PutUint32(in.Union[0:4], uint32(dx))
	binary.LittleEndian.PutUint32(in.Union[4:8], uint32(dy))
	binary.LittleEndian.PutUint32(in.Union[8:12], mouseData)
	binary.LittleEndian.PutUint32(in.Union[12:16], flags)
	return in
}

func makeKeyInput(vk, scan uint16, flags uint32) winInput {
	var in winInput
	in.Type = inputKeyboard
	binary.LittleEndian.PutUint16(in.Union[0:2], vk)
	binary.LittleEndian.PutUint16(in.Union[2:4], scan)
	binary.LittleEndian.PutUint32(in.Union[4:8], flags)
	return in
}

func sendInputs(inputs ...winInput) error {
	if len(inputs) == 0 {
		return nil
	}
	n, _, err := procSendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		unsafe.Sizeof(inputs[0]),
	)
	if int(n) != len(inputs) {
		return fmt.Errorf("SendInput 仅发送 %d/%d 个事件（可能受 UAC/管理员窗口 UIPI 限制）: %v", n, len(inputs), err)
	}
	return nil
}

func buttonFlags(button string) (down, up uint32, err error) {
	switch strings.ToLower(strings.TrimSpace(button)) {
	case "", "left":
		return mouseEventLeftDown, mouseEventLeftUp, nil
	case "right":
		return mouseEventRightDown, mouseEventRightUp, nil
	case "middle":
		return mouseEventMiddleDown, mouseEventMiddleUp, nil
	default:
		return 0, 0, fmt.Errorf("不支持的鼠标按键: %q（可选 left / right / middle）", button)
	}
}

func resolveTargetRect(info ScreenInfo, opts MouseOptions) (Rect, error) {
	if opts.CaptureRect != nil && opts.CaptureRect.Width > 0 && opts.CaptureRect.Height > 0 {
		return *opts.CaptureRect, nil
	}
	if opts.DisplayID == -1 || strings.EqualFold(opts.CoordSpace, "screen") {
		return info.VirtualRect, nil
	}
	if opts.DisplayID >= 0 && opts.DisplayID < len(info.Displays) {
		return info.Displays[opts.DisplayID].Bounds, nil
	}
	if len(info.Displays) > 0 {
		return info.Displays[0].Bounds, nil
	}
	return info.VirtualRect, nil
}

// MouseAction executes a mouse move, click, button down/up, drag, or scroll via SendInput.
func MouseAction(opts MouseOptions) (MouseResult, error) {
	ensureDPIAwareness()
	info, err := ListScreens()
	if err != nil {
		return MouseResult{}, err
	}
	if info.VirtualRect.Width <= 0 || info.VirtualRect.Height <= 0 {
		return MouseResult{}, errors.New("当前无活动桌面，无法注入鼠标事件")
	}

	op := strings.ToLower(strings.TrimSpace(opts.Op))
	if op == "" {
		op = "click"
	}

	targetRect, err := resolveTargetRect(info, opts)
	if err != nil {
		return MouseResult{}, err
	}

	if opts.PartialPos {
		return MouseResult{}, errors.New("鼠标坐标必须同时提供 x 和 y")
	}
	if (op == "move" || op == "drag") && !opts.HasPos {
		return MouseResult{}, fmt.Errorf("%s 操作需要提供 x 和 y 坐标", op)
	}

	mappedX, mappedY := info.CursorX, info.CursorY
	if opts.HasPos {
		mappedX, mappedY, err = MapPoint(opts.X, opts.Y, opts.CoordSpace, opts.RefWidth, opts.RefHeight, targetRect)
		if err != nil {
			return MouseResult{}, err
		}
	}

	moveTo := func(px, py int) error {
		dx, dy := PointToVirtualAbs(px, py, info.VirtualRect)
		return sendInputs(makeMouseInput(dx, dy, 0, mouseEventMove|mouseEventAbsolute|mouseEventVirtualDesk))
	}

	switch op {
	case "move":
		if err := moveTo(mappedX, mappedY); err != nil {
			return MouseResult{}, err
		}

	case "click":
		if pointHitsSelfWindow(mappedX, mappedY) {
			return MouseResult{}, errors.New(errSelfWindowBlocked)
		}
		downF, upF, err := buttonFlags(opts.Button)
		if err != nil {
			return MouseResult{}, err
		}
		clicks := opts.Clicks
		if clicks <= 0 {
			clicks = 1
		} else if clicks > 3 {
			clicks = 3
		}
		if opts.HasPos {
			if err := moveTo(mappedX, mappedY); err != nil {
				return MouseResult{}, err
			}
			time.Sleep(15 * time.Millisecond)
		}
		for i := 0; i < clicks; i++ {
			if err := sendInputs(makeMouseInput(0, 0, 0, downF), makeMouseInput(0, 0, 0, upF)); err != nil {
				return MouseResult{}, err
			}
			if i+1 < clicks {
				time.Sleep(40 * time.Millisecond)
			}
		}

	case "down":
		if pointHitsSelfWindow(mappedX, mappedY) {
			return MouseResult{}, errors.New(errSelfWindowBlocked)
		}
		downF, _, err := buttonFlags(opts.Button)
		if err != nil {
			return MouseResult{}, err
		}
		if opts.HasPos {
			if err := moveTo(mappedX, mappedY); err != nil {
				return MouseResult{}, err
			}
		}
		if err := sendInputs(makeMouseInput(0, 0, 0, downF)); err != nil {
			return MouseResult{}, err
		}

	case "up":
		_, upF, err := buttonFlags(opts.Button)
		if err != nil {
			return MouseResult{}, err
		}
		if opts.HasPos {
			if err := moveTo(mappedX, mappedY); err != nil {
				return MouseResult{}, err
			}
		}
		if err := sendInputs(makeMouseInput(0, 0, 0, upF)); err != nil {
			return MouseResult{}, err
		}

	case "drag":
		downF, upF, err := buttonFlags(opts.Button)
		if err != nil {
			return MouseResult{}, err
		}
		endX, endY, err := MapPoint(opts.ToX, opts.ToY, opts.CoordSpace, opts.RefWidth, opts.RefHeight, targetRect)
		if err != nil {
			return MouseResult{}, err
		}
		if pointHitsSelfWindow(mappedX, mappedY) || pointHitsSelfWindow(endX, endY) {
			return MouseResult{}, errors.New(errSelfWindowBlocked)
		}
		steps := opts.Steps
		if steps <= 0 {
			steps = 12
		} else if steps > 40 {
			steps = 40
		}
		if err := moveTo(mappedX, mappedY); err != nil {
			return MouseResult{}, err
		}
		time.Sleep(20 * time.Millisecond)
		if err := sendInputs(makeMouseInput(0, 0, 0, downF)); err != nil {
			return MouseResult{}, err
		}
		for s := 1; s <= steps; s++ {
			t := float64(s) / float64(steps)
			ix := mappedX + int(float64(endX-mappedX)*t)
			iy := mappedY + int(float64(endY-mappedY)*t)
			if err := moveTo(ix, iy); err != nil {
				_ = sendInputs(makeMouseInput(0, 0, 0, upF))
				return MouseResult{}, err
			}
			time.Sleep(10 * time.Millisecond)
		}
		if err := sendInputs(makeMouseInput(0, 0, 0, upF)); err != nil {
			return MouseResult{}, err
		}
		mappedX, mappedY = endX, endY

	case "scroll":
		if pointHitsSelfWindow(mappedX, mappedY) {
			return MouseResult{}, errors.New(errSelfWindowBlocked)
		}
		if opts.HasPos {
			if err := moveTo(mappedX, mappedY); err != nil {
				return MouseResult{}, err
			}
			time.Sleep(15 * time.Millisecond)
		}
		var evs []winInput
		if opts.DeltaY != 0 {
			dy := int32(opts.DeltaY * wheelDelta)
			evs = append(evs, makeMouseInput(0, 0, uint32(dy), mouseEventWheel))
		}
		if opts.DeltaX != 0 {
			dx := int32(opts.DeltaX * wheelDelta)
			evs = append(evs, makeMouseInput(0, 0, uint32(dx), mouseEventHWheel))
		}
		if len(evs) == 0 {
			return MouseResult{}, errors.New("scroll 操作需要提供非零的 delta_y 或 delta_x")
		}
		if err := sendInputs(evs...); err != nil {
			return MouseResult{}, err
		}

	default:
		return MouseResult{}, fmt.Errorf("不支持的鼠标操作: %q", opts.Op)
	}

	cx, cy := getCursorPos()
	return MouseResult{
		MappedX: mappedX,
		MappedY: mappedY,
		CursorX: cx,
		CursorY: cy,
	}, nil
}

func isExtendedVK(vk uint16) bool {
	switch vk {
	case VKPrior, VKNext, VKEnd, VKHome, VKLeft, VKUp, VKRight, VKDown, VKInsert, VKDelete, VKLWin:
		return true
	default:
		return false
	}
}

// KeyboardAction injects Unicode text typing or key/hotkey presses via SendInput.
func KeyboardAction(opts KeyboardOptions) (KeyboardResult, error) {
	ensureDPIAwareness()
	op := strings.ToLower(strings.TrimSpace(opts.Op))
	if op == "" {
		if opts.Text != "" {
			op = "type"
		} else {
			op = "press"
		}
	}

	if op != "up" && foregroundIsSelfWindow() {
		return KeyboardResult{}, errors.New("安全拦截：禁止通过远控向 AgentRelay 自身窗口输入键盘指令")
	}

	switch op {
	case "type":
		if opts.Text == "" {
			return KeyboardResult{}, errors.New("type 操作需要提供非空 text")
		}
		if len(opts.Text) > 8192 {
			return KeyboardResult{}, errors.New("单次输入文本过长（上限 8192 字节）")
		}
		var evs []winInput
		count := 0
		for _, r := range opts.Text {
			switch r {
			case '\r':
				continue
			case '\n':
				evs = append(evs, makeKeyInput(VKReturn, 0, 0), makeKeyInput(VKReturn, 0, keyEventKeyUp))
				count++
			case '\t':
				evs = append(evs, makeKeyInput(VKTab, 0, 0), makeKeyInput(VKTab, 0, keyEventKeyUp))
				count++
			default:
				for _, u := range utf16.Encode([]rune{r}) {
					evs = append(evs,
						makeKeyInput(0, u, keyEventUnicode),
						makeKeyInput(0, u, keyEventUnicode|keyEventKeyUp),
					)
				}
				count++
			}
		}
		// Send in modest chunks to stay well inside OS input queue limits.
		const chunk = 64
		for i := 0; i < len(evs); i += chunk {
			end := i + chunk
			if end > len(evs) {
				end = len(evs)
			}
			if err := sendInputs(evs[i:end]...); err != nil {
				return KeyboardResult{}, err
			}
		}
		return KeyboardResult{Op: "type", Count: count}, nil

	case "press":
		vk, mods, err := ParseKeyCombo(opts.Key, opts.Modifiers)
		if err != nil {
			return KeyboardResult{}, err
		}
		var evs []winInput
		for _, m := range mods {
			var fl uint32
			if isExtendedVK(m) {
				fl |= keyEventExtendedKey
			}
			evs = append(evs, makeKeyInput(m, 0, fl))
		}
		var mainFl uint32
		if isExtendedVK(vk) {
			mainFl |= keyEventExtendedKey
		}
		evs = append(evs,
			makeKeyInput(vk, 0, mainFl),
			makeKeyInput(vk, 0, mainFl|keyEventKeyUp),
		)
		for i := len(mods) - 1; i >= 0; i-- {
			var fl uint32 = keyEventKeyUp
			if isExtendedVK(mods[i]) {
				fl |= keyEventExtendedKey
			}
			evs = append(evs, makeKeyInput(mods[i], 0, fl))
		}
		if err := sendInputs(evs...); err != nil {
			return KeyboardResult{}, err
		}
		return KeyboardResult{Op: "press", Count: 1}, nil

	case "down", "up":
		vk, mods, err := ParseKeyCombo(opts.Key, opts.Modifiers)
		if err != nil {
			return KeyboardResult{}, err
		}
		var evs []winInput
		makeEv := func(code uint16, up bool) winInput {
			var fl uint32
			if isExtendedVK(code) {
				fl |= keyEventExtendedKey
			}
			if up {
				fl |= keyEventKeyUp
			}
			return makeKeyInput(code, 0, fl)
		}
		if op == "down" {
			for _, m := range mods {
				evs = append(evs, makeEv(m, false))
			}
			evs = append(evs, makeEv(vk, false))
		} else {
			evs = append(evs, makeEv(vk, true))
			for i := len(mods) - 1; i >= 0; i-- {
				evs = append(evs, makeEv(mods[i], true))
			}
		}
		if err := sendInputs(evs...); err != nil {
			return KeyboardResult{}, err
		}
		return KeyboardResult{Op: op, Count: len(evs)}, nil

	default:
		return KeyboardResult{}, fmt.Errorf("不支持的键盘操作: %q（可选 type / press / down / up）", opts.Op)
	}
}

// CancelMouseHold releases without moving the pointer or looking up a display
// that might have disappeared during disconnect.
func CancelMouseHold(button string) error {
	_, up, err := buttonFlags(button)
	if err != nil {
		return err
	}
	return sendInputs(makeMouseInput(0, 0, 0, up))
}
