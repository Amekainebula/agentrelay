//go:build !windows

package desktop

// Overlay is a no-op stub on non-Windows platforms.
type Overlay struct{}

// NewOverlay creates a no-op overlay on non-Windows platforms.
func NewOverlay(func()) *Overlay { return &Overlay{} }

// Show is a no-op on non-Windows platforms.
func (*Overlay) Show(string, string) {}

// Update is a no-op on non-Windows platforms.
func (*Overlay) Update(string) {}

// Hide is a no-op on non-Windows platforms.
func (*Overlay) Hide() {}

// Close is a no-op on non-Windows platforms.
func (*Overlay) Close() {}
