package desktop

import "testing"

func TestMapPointImageNormalizedAndScreen(t *testing.T) {
	// Secondary monitor positioned to the left of primary with negative X coordinates.
	leftMon := Rect{Left: -1920, Top: 0, Width: 1920, Height: 1080}

	x, y, err := MapPoint(640, 360, "image", 1280, 720, leftMon)
	if err != nil {
		t.Fatalf("MapPoint image failed: %v", err)
	}
	if x < -962 || x > -959 || y < 539 || y > 541 {
		t.Fatalf("unexpected image mapping: got (%d, %d), want near (-960, 540)", x, y)
	}

	nx, ny, err := MapPoint(500, 1000, "normalized", 0, 0, leftMon)
	if err != nil {
		t.Fatalf("MapPoint normalized failed: %v", err)
	}
	if nx != -960 && nx != -961 {
		t.Fatalf("unexpected normalized x: %d", nx)
	}
	if ny != 1079 {
		t.Fatalf("unexpected normalized y: %d, want 1079", ny)
	}

	sx, sy, err := MapPoint(-2500, 2000, "screen", 0, 0, leftMon)
	if err != nil {
		t.Fatalf("MapPoint screen failed: %v", err)
	}
	if sx != -1920 || sy != 1079 {
		t.Fatalf("expected clamped (-1920, 1079), got (%d, %d)", sx, sy)
	}

	if _, _, err := MapPoint(1300, 100, "image", 1280, 720, leftMon); err == nil {
		t.Fatal("expected out-of-bounds image point to fail")
	}

	// 4K -> 1280 edge precision: ScreenToImage and MapPoint must stay within <= 2px across the full display.
	uhd := Rect{Left: 0, Top: 0, Width: 3840, Height: 2160}
	ix, iy, ok := ScreenToImage(3839, 2159, uhd, 1280, 720)
	if !ok || ix != 1279 || iy != 719 {
		t.Fatalf("ScreenToImage bottom-right = (%d, %d, %v), want (1279, 719, true)", ix, iy, ok)
	}
	rx, ry, err := MapPoint(ix, iy, "image", 1280, 720, uhd)
	if err != nil {
		t.Fatalf("MapPoint 4K bottom-right failed: %v", err)
	}
	if rx != 3839 || ry != 2159 {
		t.Fatalf("MapPoint 4K bottom-right = (%d, %d), want (3839, 2159)", rx, ry)
	}
}

func TestPointToVirtualAbs(t *testing.T) {
	vrect := Rect{Left: -1920, Top: 0, Width: 3840, Height: 1080}
	dx, dy := PointToVirtualAbs(-1920, 0, vrect)
	if dx != 0 || dy != 0 {
		t.Fatalf("top-left virtual corner = (%d, %d), want (0, 0)", dx, dy)
	}
	dx, dy = PointToVirtualAbs(1919, 1079, vrect)
	if dx != 65535 || dy != 65535 {
		t.Fatalf("bottom-right virtual corner = (%d, %d), want (65535, 65535)", dx, dy)
	}
}

func TestParseKeyCombo(t *testing.T) {
	vk, mods, err := ParseKeyCombo("ctrl+shift+s", nil)
	if err != nil {
		t.Fatalf("ParseKeyCombo failed: %v", err)
	}
	if vk != uint16('S') || len(mods) != 2 || mods[0] != VKControl || mods[1] != VKShift {
		t.Fatalf("unexpected combo parse: vk=%#x mods=%#v", vk, mods)
	}

	vk, mods, err = ParseKeyCombo("enter", []string{"alt"})
	if err != nil {
		t.Fatalf("ParseKeyCombo alt+enter failed: %v", err)
	}
	if vk != VKReturn || len(mods) != 1 || mods[0] != VKMenu {
		t.Fatalf("unexpected alt+enter parse: vk=%#x mods=%#v", vk, mods)
	}

	vk, mods, err = ParseKeyCombo("ctrl++", nil)
	if err != nil {
		t.Fatalf("ParseKeyCombo ctrl++ failed: %v", err)
	}
	if vk != 0xBB || len(mods) != 1 || mods[0] != VKControl {
		t.Fatalf("unexpected ctrl++ parse: vk=%#x mods=%#v", vk, mods)
	}

	vk, mods, err = ParseKeyCombo("ctrl+shift++", nil)
	if err != nil {
		t.Fatalf("ParseKeyCombo ctrl+shift++ failed: %v", err)
	}
	if vk != 0xBB || len(mods) != 2 || mods[0] != VKControl || mods[1] != VKShift {
		t.Fatalf("unexpected ctrl+shift++ parse: vk=%#x mods=%#v", vk, mods)
	}

	vk, mods, err = ParseKeyCombo("+", nil)
	if err != nil || vk != 0xBB || len(mods) != 0 {
		t.Fatalf("unexpected '+' parse: vk=%#x mods=%#v err=%v", vk, mods, err)
	}

	for _, name := range []string{"capslock", "numpad5", "printscreen", "apps", "numlock"} {
		if _, _, err := ParseKeyCombo(name, nil); err != nil {
			t.Fatalf("ParseKeyCombo(%q) failed: %v", name, err)
		}
	}

	if _, _, err := ParseKeyCombo("unknown_key_xyz", nil); err == nil {
		t.Fatal("expected unknown key to error")
	}
}
