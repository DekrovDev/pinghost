//go:build windows

package win

import (
	"image"
	"testing"
)

func TestCapsuleLayoutAndHitTest(t *testing.T) {
	cl := computeCapsuleLayout(1.0)
	if cl.Width <= 0 || cl.Height <= 0 {
		t.Fatalf("invalid capsule dimensions: %dx%d", cl.Width, cl.Height)
	}
	if len(cl.Buttons) != 5 {
		t.Fatalf("expected 5 capsule buttons, got %d", len(cl.Buttons))
	}
	for _, b := range cl.Buttons {
		mid := image.Pt((b.Rect.Min.X+b.Rect.Max.X)/2, (b.Rect.Min.Y+b.Rect.Max.Y)/2)
		if got := hitTestCapsule(cl, mid); got != b.ID {
			t.Fatalf("hitTestCapsule(%v) = %q, want %q", mid, got, b.ID)
		}
	}
	if got := hitTestCapsule(cl, image.Pt(0, 0)); got != "" {
		t.Fatalf("expected empty hit outside buttons, got %q", got)
	}
}

func TestRenderCapsuleAndBorderBitmap(t *testing.T) {
	cl := computeCapsuleLayout(1.0)
	st := &TrackedState{Pinned: true, Ghost: true, OpacityPercent: 65}
	capImg := renderCapsuleBitmap(st, cl, 1.0, "ghost")
	if capImg.Bounds().Dx() != cl.Width || capImg.Bounds().Dy() != cl.Height {
		t.Fatalf("unexpected capsule bitmap size: %v", capImg.Bounds())
	}
	brdImg := renderBorderBitmap(300, 200, true)
	if brdImg.Bounds().Dx() != 300 || brdImg.Bounds().Dy() != 200 {
		t.Fatalf("unexpected border bitmap size: %v", brdImg.Bounds())
	}
}

func TestWin32GDIAndLayeredSmoke(t *testing.T) {
	icon := createPinGhostTrayIcon()
	if icon == 0 {
		t.Fatal("createPinGhostTrayIcon returned 0")
	}
	_, _, _ = pDestroyIcon.Call(icon)

	cl := computeCapsuleLayout(1.0)
	st := &TrackedState{Pinned: true, Ghost: false, OpacityPercent: 80}
	bmp := renderCapsuleBitmap(st, cl, 1.0, "")
	if bmp == nil || bmp.Bounds().Empty() {
		t.Fatal("renderCapsuleBitmap returned empty image")
	}
	// Verify DrawTextNRGBA paints non-zero pixels for percentage label.
	nonZero := 0
	for i := 3; i < len(bmp.Pix); i += 4 {
		if bmp.Pix[i] > 0 {
			nonZero++
		}
	}
	if nonZero == 0 {
		t.Fatal("expected non-zero alpha pixels in rendered capsule")
	}
}
