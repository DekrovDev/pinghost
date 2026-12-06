//go:build windows

package win

import (
	"image"
	"image/color"
	"math"
	"unsafe"
)

// DrawTextNRGBA renders crisp anti-aliased Segoe UI text with true alpha onto dst using a scratch GDI DIB.
func DrawTextNRGBA(dst *image.NRGBA, text string, r image.Rectangle, pxHeight int, bold bool, c color.NRGBA, alignCenter bool) {
	if dst == nil || text == "" || r.Empty() {
		return
	}
	w, h := r.Dx(), r.Dy()
	screenDC, _, _ := pGetDC.Call(0)
	memDC, _, _ := pCreateCompatibleDC.Call(screenDC)
	_, _, _ = pReleaseDC.Call(0, screenDC)
	if memDC == 0 {
		return
	}
	defer pDeleteDC.Call(memDC)

	bmi := bitmapInfo{
		BmiHeader: bitmapInfoHeader{
			BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
			BiWidth:       int32(w),
			BiHeight:      -int32(h),
			BiPlanes:      1,
			BiBitCount:    32,
			BiCompression: 0,
		},
	}
	var bitsPtr unsafe.Pointer
	hbmp, _, _ := pCreateDIBSection.Call(memDC, uintptr(unsafe.Pointer(&bmi)), 0, uintptr(unsafe.Pointer(&bitsPtr)), 0, 0)
	if hbmp == 0 || bitsPtr == nil {
		return
	}
	defer pDeleteObject.Call(hbmp)
	oldBmp, _, _ := pSelectObject.Call(memDC, hbmp)
	defer pSelectObject.Call(memDC, oldBmp)

	buf := unsafe.Slice((*byte)(bitsPtr), w*h*4)
	for i := range buf {
		buf[i] = 0
	}

	weight := uintptr(400)
	if bold {
		weight = 600
	}
	fnt, _, _ := pCreateFontW.Call(
		uintptr(pxHeight), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 4, 0,
		uintptr(unsafe.Pointer(utf16Ptr("Segoe UI"))),
	)
	if fnt != 0 {
		oldFnt, _, _ := pSelectObject.Call(memDC, fnt)
		defer func() {
			_, _, _ = pSelectObject.Call(memDC, oldFnt)
			_, _, _ = pDeleteObject.Call(fnt)
		}()
	}

	_, _, _ = pSetBkMode.Call(memDC, 1) // TRANSPARENT
	_, _, _ = pSetTextColor.Call(memDC, 0x00FFFFFF)
	rc := rect{0, 0, int32(w), int32(h)}
	flags := uintptr(0x20 | 0x04 | 0x8000) // DT_SINGLELINE | DT_VCENTER | DT_END_ELLIPSIS
	if alignCenter {
		flags |= 0x01 // DT_CENTER
	}
	_, _, _ = pDrawTextW.Call(memDC, uintptr(unsafe.Pointer(utf16Ptr(text))), ^uintptr(0), uintptr(unsafe.Pointer(&rc)), flags)

	dw, dh := dst.Bounds().Dx(), dst.Bounds().Dy()
	ca := float64(c.A) / 255.0
	for y := 0; y < h; y++ {
		dy := r.Min.Y + y
		if dy < 0 || dy >= dh {
			continue
		}
		sRow := y * w * 4
		dRow := dy * dst.Stride
		for x := 0; x < w; x++ {
			dx := r.Min.X + x
			if dx < 0 || dx >= dw {
				continue
			}
			so := sRow + x*4
			lum := buf[so]
			if buf[so+1] > lum {
				lum = buf[so+1]
			}
			if buf[so+2] > lum {
				lum = buf[so+2]
			}
			if lum == 0 {
				continue
			}
			a := (float64(lum) / 255.0) * ca
			off := dRow + dx*4
			blendPixel(dst.Pix[off:off+4], c.R, c.G, c.B, a)
		}
	}
}

func updateLayeredFromNRGBA(hwnd uintptr, img *image.NRGBA, screenPos image.Point, constAlpha uint8) {
	if hwnd == 0 || img == nil {
		return
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return
	}
	screenDC, _, _ := pGetDC.Call(0)
	memDC, _, _ := pCreateCompatibleDC.Call(screenDC)
	defer func() {
		_, _, _ = pDeleteDC.Call(memDC)
		_, _, _ = pReleaseDC.Call(0, screenDC)
	}()
	if memDC == 0 {
		return
	}

	bmi := bitmapInfo{
		BmiHeader: bitmapInfoHeader{
			BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
			BiWidth:       int32(w),
			BiHeight:      -int32(h),
			BiPlanes:      1,
			BiBitCount:    32,
			BiCompression: 0,
		},
	}
	var bitsPtr unsafe.Pointer
	hbmp, _, _ := pCreateDIBSection.Call(memDC, uintptr(unsafe.Pointer(&bmi)), 0, uintptr(unsafe.Pointer(&bitsPtr)), 0, 0)
	if hbmp == 0 || bitsPtr == nil {
		return
	}
	defer pDeleteObject.Call(hbmp)
	oldBmp, _, _ := pSelectObject.Call(memDC, hbmp)
	defer pSelectObject.Call(memDC, oldBmp)

	dst := unsafe.Slice((*byte)(bitsPtr), w*h*4)
	for y := 0; y < h; y++ {
		sRow := y * img.Stride
		dRow := y * w * 4
		for x := 0; x < w; x++ {
			so := sRow + x*4
			do := dRow + x*4
			a := img.Pix[so+3]
			if a == 0 {
				dst[do], dst[do+1], dst[do+2], dst[do+3] = 0, 0, 0, 0
				continue
			}
			if a == 255 {
				dst[do] = img.Pix[so+2]
				dst[do+1] = img.Pix[so+1]
				dst[do+2] = img.Pix[so]
				dst[do+3] = 255
				continue
			}
			fa := float64(a) / 255.0
			dst[do] = uint8(math.Round(float64(img.Pix[so+2]) * fa))
			dst[do+1] = uint8(math.Round(float64(img.Pix[so+1]) * fa))
			dst[do+2] = uint8(math.Round(float64(img.Pix[so]) * fa))
			dst[do+3] = a
		}
	}

	ptDst := point{X: int32(screenPos.X), Y: int32(screenPos.Y)}
	ptSrc := point{X: 0, Y: 0}
	sz := size{CX: int32(w), CY: int32(h)}
	blend := blendFunction{
		BlendOp:             0, // AC_SRC_OVER
		BlendFlags:          0,
		SourceConstantAlpha: constAlpha,
		AlphaFormat:         1, // AC_SRC_ALPHA
	}
	_, _, _ = pUpdateLayeredWindow.Call(
		hwnd,
		screenDC,
		uintptr(unsafe.Pointer(&ptDst)),
		uintptr(unsafe.Pointer(&sz)),
		memDC,
		uintptr(unsafe.Pointer(&ptSrc)),
		0,
		uintptr(unsafe.Pointer(&blend)),
		ulwAlpha,
	)
}
