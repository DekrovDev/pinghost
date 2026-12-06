//go:build windows

package win

import "testing"

func TestIsProtectedSystemClass(t *testing.T) {
	protected := []string{"Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd"}
	for _, cls := range protected {
		if !IsProtectedSystemClass(cls) {
			t.Fatalf("expected %q to be protected", cls)
		}
	}
	if IsProtectedSystemClass("Notepad") {
		t.Fatal("Notepad should not be protected")
	}
}

func TestClampAndOpacityByte(t *testing.T) {
	if got := clampOpacityPercent(5); got != 15 {
		t.Fatalf("clamp(5) = %d, want 15", got)
	}
	if got := clampOpacityPercent(150); got != 100 {
		t.Fatalf("clamp(150) = %d, want 100", got)
	}
	if got := opacityPercentToByte(100); got != 255 {
		t.Fatalf("byte(100) = %d, want 255", got)
	}
	if got := opacityPercentToByte(50); got < 126 || got > 129 {
		t.Fatalf("byte(50) = %d, want ~128", got)
	}
}

func TestOwnWindowExclusion(t *testing.T) {
	sm := NewStateManager()
	sm.RegisterOwnWindow(0x1234)
	if !sm.IsOwnWindow(0x1234) {
		t.Fatal("expected own window to be registered")
	}
	if sm.CanTargetWindow(0x1234) {
		t.Fatal("own window must not be targetable")
	}
	sm.UnregisterOwnWindow(0x1234)
	if sm.IsOwnWindow(0x1234) {
		t.Fatal("expected own window to be unregistered")
	}
}

func TestFormatStateBadge(t *testing.T) {
	st := &TrackedState{Pinned: true, OpacityPercent: 65, Ghost: true}
	if got := FormatStateBadge(st); got != "PIN · 65% · GHOST" {
		t.Fatalf("FormatStateBadge = %q", got)
	}
}
