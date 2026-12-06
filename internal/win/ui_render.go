//go:build windows

package win

import (
	"fmt"
	"image"
	"image/color"
	"math"
)

type hitRegion struct {
	ID   string
	Rect image.Rectangle
}

type capsuleLayout struct {
	Width    int
	Height   int
	PillRect image.Rectangle
	Buttons  []hitRegion
}

// computeCapsuleLayout builds the DekShot-style Ghost UI floating control pill for a tracked window.
func computeCapsuleLayout(scale float64) capsuleLayout {
	btnW := int(math.Round(22 * scale))
	pctW := int(math.Round(38 * scale))
	btnH := int(math.Round(18 * scale))
	gap := int(math.Round(3 * scale))
	padX := int(math.Round(5 * scale))
	padY := int(math.Round(4 * scale))

	ids := []string{"minus", "pct", "plus", "ghost", "close"}
	widths := []int{btnW, pctW, btnW, btnW, btnW}

	totalBtnsW := 0
	for i, w := range widths {
		totalBtnsW += w
		if i > 0 {
			totalBtnsW += gap
		}
	}
	pillW := totalBtnsW + padX*2
	pillH := btnH + padY*2
	extraTipH := int(math.Round(20 * scale))

	pillRect := image.Rect(2, 2, 2+pillW, 2+pillH)
	btns := make([]hitRegion, 0, len(ids))
	bx := pillRect.Min.X + padX
	by := pillRect.Min.Y + padY
	for i, id := range ids {
		btns = append(btns, hitRegion{
			ID:   id,
			Rect: image.Rect(bx, by, bx+widths[i], by+btnH),
		})
		bx += widths[i] + gap
	}
	return capsuleLayout{
		Width:    pillW + 4,
		Height:   pillH + 4 + extraTipH,
		PillRect: pillRect,
		Buttons:  btns,
	}
}

// renderCapsuleBitmap renders the DekShot Ghost-UI capsule with opacity controls, Ghost toggle, and Restore button.
func renderCapsuleBitmap(st *TrackedState, cl capsuleLayout, scale float64, hoverBtn string) *image.NRGBA {
	canvas := image.NewNRGBA(image.Rect(0, 0, cl.Width, cl.Height))
	if st == nil {
		return canvas
	}
	drawGhostCapsule(canvas, cl.PillRect, false, 0.96)

	for _, btn := range cl.Buttons {
		isHov := hoverBtn == btn.ID
		activeHighlight := btn.ID == "ghost" && st.Ghost
		drawGhostCapsule(canvas, btn.Rect, isHov || activeHighlight, 1.0)

		if btn.ID == "pct" {
			txt := fmt.Sprintf("%d%%", st.OpacityPercent)
			tc := color.NRGBA{R: 235, G: 238, B: 245, A: 235}
			if isHov {
				tc = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
			}
			DrawTextNRGBA(canvas, txt, btn.Rect, int(math.Round(10.5*scale)), false, tc, true)
			continue
		}

		icCol := color.NRGBA{R: 235, G: 238, B: 245, A: 235}
		if btn.ID == "close" && isHov {
			icCol = color.NRGBA{R: 252, G: 165, B: 165, A: 255}
		} else if btn.ID == "ghost" && st.Ghost {
			icCol = color.NRGBA{R: 147, G: 197, B: 253, A: 255}
		} else if isHov {
			icCol = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		}
		drawCapsuleIcon(canvas, btn.ID, btn.Rect, scale, icCol)
	}

	var tip string
	switch hoverBtn {
	case "minus":
		tip = "Opacity -"
	case "pct":
		tip = "Reset 100%"
	case "plus":
		tip = "Opacity +"
	case "ghost":
		if st.Ghost {
			tip = "Ghost ON"
		} else {
			tip = "Click-Through"
		}
	case "close":
		tip = "Restore"
	}
	if tip != "" {
		tipW := clampIntWin(int(math.Round(float64(len(tip)*6+14)*scale)), int(math.Round(44*scale)), cl.Width-4)
		tipH := int(math.Round(16 * scale))
		tx := (cl.Width - tipW) / 2
		ty := cl.PillRect.Max.Y + int(math.Round(2*scale))
		tipR := image.Rect(tx, ty, tx+tipW, ty+tipH)
		drawGhostCapsule(canvas, tipR, false, 0.96)
		tc := color.NRGBA{R: 245, G: 247, B: 252, A: 240}
		DrawTextNRGBA(canvas, tip, tipR, int(math.Round(10*scale)), false, tc, true)
	}
	return canvas
}

// renderBorderBitmap renders a crisp 1px DekShot-style hairline frame around the pinned/ghosted window.
func renderBorderBitmap(w, h int, ghost bool) *image.NRGBA {
	canvas := image.NewNRGBA(image.Rect(0, 0, w, h))
	if w < 8 || h < 8 {
		return canvas
	}
	borderCol := color.NRGBA{R: 212, G: 212, B: 216, A: 145}
	if ghost {
		borderCol = color.NRGBA{R: 147, G: 197, B: 253, A: 175}
	}
	drawRoundedPanel(canvas, image.Rect(1, 1, w-1, h-1), 6.0, color.NRGBA{}, borderCol)
	return canvas
}

func drawCapsuleIcon(dst *image.NRGBA, id string, r image.Rectangle, scale float64, c color.NRGBA) {
	cx := float64(r.Min.X+r.Max.X) * 0.5
	cy := float64(r.Min.Y+r.Max.Y) * 0.5
	u := math.Min(float64(r.Dx()), float64(r.Dy())) * 0.25
	lw := math.Max(0.75, 0.8*scale)

	switch id {
	case "minus":
		drawAALine(dst, cx-u*0.8, cy, cx+u*0.8, cy, lw, c)
	case "plus":
		drawAALine(dst, cx-u*0.8, cy, cx+u*0.8, cy, lw, c)
		drawAALine(dst, cx, cy-u*0.8, cx, cy+u*0.8, lw, c)
	case "ghost":
		// Crisp pass-through/ghost ring + diagonal/dot motif
		drawAAStrokeRect(dst, cx-u*0.85, cy-u*0.75, cx+u*0.85, cy+u*0.75, lw, c)
		drawAADot(dst, cx, cy, lw*1.45, c)
	case "close":
		arm := u * 0.78
		drawAALine(dst, cx-arm, cy-arm, cx+arm, cy+arm, lw, c)
		drawAALine(dst, cx+arm, cy-arm, cx-arm, cy+arm, lw, c)
	}
}

// drawRoundedPanel draws an anti-aliased SDF rounded rectangle with optional fill and 1px hairline border.
func drawRoundedPanel(dst *image.NRGBA, r image.Rectangle, radius float64, fill color.NRGBA, border color.NRGBA) {
	if dst == nil || r.Empty() {
		return
	}
	dw, dh := dst.Bounds().Dx(), dst.Bounds().Dy()
	minX := maxIntWin(0, r.Min.X-1)
	minY := maxIntWin(0, r.Min.Y-1)
	maxX := minIntWin(dw, r.Max.X+1)
	maxY := minIntWin(dh, r.Max.Y+1)

	x0, y0 := float64(r.Min.X)+0.5, float64(r.Min.Y)+0.5
	x1, y1 := float64(r.Max.X)-0.5, float64(r.Max.Y)-0.5
	cx := (x0 + x1) * 0.5
	cy := (y0 + y1) * 0.5
	hw := (x1 - x0) * 0.5
	hh := (y1 - y0) * 0.5
	rad := math.Min(radius, math.Min(hw, hh))

	innerX0 := int(math.Ceil(cx - (hw - rad) - 2))
	innerX1 := int(math.Floor(cx + (hw - rad) + 2))
	innerY0 := int(math.Ceil(cy - (hh - rad) - 2))
	innerY1 := int(math.Floor(cy + (hh - rad) + 2))

	for y := minY; y < maxY; y++ {
		py := float64(y) + 0.5
		dRow := y * dst.Stride
		inMidY := y >= innerY0 && y < innerY1
		for x := minX; x < maxX; x++ {
			if fill.A == 0 && inMidY && x >= innerX0 && x < innerX1 {
				x = innerX1 - 1
				continue
			}
			px := float64(x) + 0.5
			qx := math.Abs(px-cx) - (hw - rad)
			qy := math.Abs(py-cy) - (hh - rad)
			var d float64
			if qx <= 0 && qy <= 0 {
				d = math.Max(qx, qy) - rad
			} else {
				d = math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) - rad
			}
			if d >= 0.75 {
				continue
			}
			cov := smoothStep01((0.75 - d) / 1.5)
			off := dRow + x*4
			if fill.A > 0 {
				blendPixel(dst.Pix[off:off+4], fill.R, fill.G, fill.B, (float64(fill.A)/255.0)*cov)
			}
			if border.A > 0 && d > -0.95 {
				rim := smoothStep01((d+0.95)/0.5) * smoothStep01((0.75-d)/0.5)
				blendPixel(dst.Pix[off:off+4], border.R, border.G, border.B, (float64(border.A)/255.0)*rim)
			}
		}
	}
}

// drawGhostCapsule renders a DekShot/Ghost UI adaptive capsule:
// full semicircular pill ends, vertical gradient #27272d -> #1f1f23 (#2d2d33 on hover),
// and a crisp 0.8px white rim (alpha 40 normal, 66 hover).
func drawGhostCapsule(dst *image.NRGBA, r image.Rectangle, hover bool, opacity float64) {
	if dst == nil || r.Empty() || opacity <= 0.005 {
		return
	}
	dw, dh := dst.Bounds().Dx(), dst.Bounds().Dy()
	minX := maxIntWin(0, r.Min.X-1)
	minY := maxIntWin(0, r.Min.Y-1)
	maxX := minIntWin(dw, r.Max.X+1)
	maxY := minIntWin(dh, r.Max.Y+1)

	x0, y0 := float64(r.Min.X)+0.5, float64(r.Min.Y)+0.5
	x1, y1 := float64(r.Max.X)-0.5, float64(r.Max.Y)-0.5
	cx := (x0 + x1) * 0.5
	cy := (y0 + y1) * 0.5
	hw := (x1 - x0) * 0.5
	hh := (y1 - y0) * 0.5
	rad := math.Min(hw, hh)

	topR, topG, topB := 39.0, 39.0, 45.0
	rimA := 40.0 / 255.0
	if hover {
		topR, topG, topB = 45.0, 45.0, 51.0
		rimA = 66.0 / 255.0
	}
	botR, botG, botB := 31.0, 31.0, 35.0
	fillBaseA := (242.0 / 255.0) * opacity
	rimBaseA := rimA * opacity
	spanY := math.Max(1.0, y1-y0)

	for y := minY; y < maxY; y++ {
		py := float64(y) + 0.5
		ty := clampFloatWin((py-y0)/spanY, 0, 1)
		fr := uint8(math.Round(topR*(1-ty) + botR*ty))
		fg := uint8(math.Round(topG*(1-ty) + botG*ty))
		fb := uint8(math.Round(topB*(1-ty) + botB*ty))
		dRow := y * dst.Stride
		for x := minX; x < maxX; x++ {
			px := float64(x) + 0.5
			qx := math.Abs(px-cx) - (hw - rad)
			qy := math.Abs(py-cy) - (hh - rad)
			var d float64
			if qx <= 0 && qy <= 0 {
				d = math.Max(qx, qy) - rad
			} else {
				d = math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) - rad
			}
			if d >= 0.75 {
				continue
			}
			cov := smoothStep01((0.75 - d) / 1.5)
			off := dRow + x*4
			blendPixel(dst.Pix[off:off+4], fr, fg, fb, fillBaseA*cov)
			if d > -0.95 {
				rim := smoothStep01((d+0.95)/0.5) * smoothStep01((0.75-d)/0.5)
				blendPixel(dst.Pix[off:off+4], 255, 255, 255, rimBaseA*rim)
			}
		}
	}
}

func drawAAStrokeRect(dst *image.NRGBA, x0, y0, x1, y1, lw float64, c color.NRGBA) {
	drawAALine(dst, x0, y0, x1, y0, lw, c)
	drawAALine(dst, x1, y0, x1, y1, lw, c)
	drawAALine(dst, x1, y1, x0, y1, lw, c)
	drawAALine(dst, x0, y1, x0, y0, lw, c)
}

func drawAADot(dst *image.NRGBA, cx, cy, r float64, c color.NRGBA) {
	dw, dh := dst.Bounds().Dx(), dst.Bounds().Dy()
	minX := maxIntWin(0, int(math.Floor(cx-r-1.5)))
	minY := maxIntWin(0, int(math.Floor(cy-r-1.5)))
	maxX := minIntWin(dw-1, int(math.Ceil(cx+r+1.5)))
	maxY := minIntWin(dh-1, int(math.Ceil(cy+r+1.5)))
	baseA := float64(c.A) / 255.0
	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		row := y * dst.Stride
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			d := math.Hypot(px-cx, py-cy) - r
			if d >= 0.8 {
				continue
			}
			cov := smoothStep01((0.8 - d) / 1.6)
			off := row + x*4
			blendPixel(dst.Pix[off:off+4], c.R, c.G, c.B, baseA*cov)
		}
	}
}

func drawAALine(dst *image.NRGBA, x0, y0, x1, y1, r float64, c color.NRGBA) {
	dw, dh := dst.Bounds().Dx(), dst.Bounds().Dy()
	minX := maxIntWin(0, int(math.Floor(math.Min(x0, x1)-r-1.5)))
	minY := maxIntWin(0, int(math.Floor(math.Min(y0, y1)-r-1.5)))
	maxX := minIntWin(dw-1, int(math.Ceil(math.Max(x0, x1)+r+1.5)))
	maxY := minIntWin(dh-1, int(math.Ceil(math.Max(y0, y1)+r+1.5)))

	dx := x1 - x0
	dy := y1 - y0
	lenSq := dx*dx + dy*dy
	baseA := float64(c.A) / 255.0

	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		row := y * dst.Stride
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			var dist float64
			if lenSq < 0.0001 {
				dist = math.Hypot(px-x0, py-y0)
			} else {
				t := ((px-x0)*dx + (py-y0)*dy) / lenSq
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
				projX := x0 + t*dx
				projY := y0 + t*dy
				dist = math.Hypot(px-projX, py-projY)
			}
			d := dist - r
			if d >= 0.75 {
				continue
			}
			cov := smoothStep01((0.75 - d) / 1.5)
			off := row + x*4
			blendPixel(dst.Pix[off:off+4], c.R, c.G, c.B, baseA*cov)
		}
	}
}

func blendPixel(dst []uint8, sr, sg, sb uint8, sa float64) {
	if sa >= 1 && dst[3] == 0 {
		dst[0], dst[1], dst[2], dst[3] = sr, sg, sb, 255
		return
	}
	da := float64(dst[3]) / 255.0
	outA := sa + da*(1.0-sa)
	if outA <= 0.0001 {
		dst[0], dst[1], dst[2], dst[3] = 0, 0, 0, 0
		return
	}
	inv := 1.0 / outA
	dst[0] = uint8(math.Round((float64(sr)*sa + float64(dst[0])*da*(1-sa)) * inv))
	dst[1] = uint8(math.Round((float64(sg)*sa + float64(dst[1])*da*(1-sa)) * inv))
	dst[2] = uint8(math.Round((float64(sb)*sa + float64(dst[2])*da*(1-sa)) * inv))
	dst[3] = uint8(math.Round(outA * 255.0))
}

func smoothStep01(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return t * t * (3.0 - 2.0*t)
}

func minIntWin(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxIntWin(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func clampIntWin(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampFloatWin(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
