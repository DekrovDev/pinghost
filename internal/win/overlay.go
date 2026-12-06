//go:build windows

package win

import (
	"image"
	"syscall"
	"unsafe"
)

const (
	borderClassName  = "PinGhostBorderClass"
	capsuleClassName = "PinGhostCapsuleClass"
)

type targetOverlay struct {
	targetHWND  uintptr
	borderHWND  uintptr
	capsuleHWND uintptr
	lastRect    rect
	lastGhost   bool
	lastOpacity int
	lastHover   string
	layout      capsuleLayout
	scale       float64
	classesReg  bool
}

// OverlayManager manages DekShot-style hairline borders and clickable Ghost capsules for tracked windows.
type OverlayManager struct {
	app      *App
	overlays map[uintptr]*targetOverlay
	byCap    map[uintptr]*targetOverlay
	regDone  bool
}

func newOverlayManager(app *App) *OverlayManager {
	return &OverlayManager{
		app:      app,
		overlays: make(map[uintptr]*targetOverlay),
		byCap:    make(map[uintptr]*targetOverlay),
	}
}

func (om *OverlayManager) ensureClasses(hInst uintptr) {
	if om.regDone {
		return
	}
	arrow, _, _ := pLoadCursorW.Call(0, idcArrow)
	borderWC := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(borderWndProc),
		HInstance:     hInst,
		HCursor:       arrow,
		LpszClassName: utf16Ptr(borderClassName),
	}
	_, _, _ = pRegisterClassExW.Call(uintptr(unsafe.Pointer(&borderWC)))

	capWC := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(capsuleWndProc),
		HInstance:     hInst,
		HCursor:       arrow,
		LpszClassName: utf16Ptr(capsuleClassName),
	}
	_, _, _ = pRegisterClassExW.Call(uintptr(unsafe.Pointer(&capWC)))
	om.regDone = true
}

// SyncAll updates or destroys overlays to match the current StateManager and Config.
func (om *OverlayManager) SyncAll() {
	if om.app == nil {
		return
	}
	hInst, _, _ := pGetModuleHandleW.Call(0)
	om.ensureClasses(hInst)

	tracked := om.app.state.TrackedList()
	activeSet := make(map[uintptr]bool, len(tracked))
	for _, st := range tracked {
		activeSet[st.HWND] = true
		om.syncOne(st, hInst)
	}
	for hw := range om.overlays {
		if !activeSet[hw] {
			om.destroyOne(hw)
		}
	}
	if len(tracked) > 0 {
		keepTaskbarAboveTopmost()
	}
}

func (om *OverlayManager) DestroyAll() {
	for hw := range om.overlays {
		om.destroyOne(hw)
	}
}

func (om *OverlayManager) destroyOne(targetHWND uintptr) {
	ov, ok := om.overlays[targetHWND]
	if !ok {
		return
	}
	if ov.borderHWND != 0 {
		om.app.state.UnregisterOwnWindow(ov.borderHWND)
		_, _, _ = pDestroyWindow.Call(ov.borderHWND)
	}
	if ov.capsuleHWND != 0 {
		delete(om.byCap, ov.capsuleHWND)
		om.app.state.UnregisterOwnWindow(ov.capsuleHWND)
		_, _, _ = pDestroyWindow.Call(ov.capsuleHWND)
	}
	delete(om.overlays, targetHWND)
}

func (om *OverlayManager) syncOne(st *TrackedState, hInst uintptr) {
	ov, ok := om.overlays[st.HWND]
	if !ok {
		ov = &targetOverlay{
			targetHWND: st.HWND,
		}
		om.overlays[st.HWND] = ov
	}

	hidden := !isWindowValid(st.HWND) || !isWindowVisible(st.HWND) || isWindowMinimized(st.HWND) || isWindowCloaked(st.HWND)
	if hidden {
		if ov.borderHWND != 0 {
			_, _, _ = pShowWindow.Call(ov.borderHWND, swHide)
		}
		if ov.capsuleHWND != 0 {
			_, _, _ = pShowWindow.Call(ov.capsuleHWND, swHide)
		}
		return
	}

	r, okRect := getWindowExtendedRect(st.HWND)
	if !okRect {
		return
	}
	scale := getWindowScale(st.HWND)

	// 1. Hairline border overlay (always click-through; inset cleanly on maximized windows so it doesn't bleed over taskbar)
	if om.app.cfg.ShowBorder && !(om.app.taskbarYield && isWindowMaximized(st.HWND)) {
		if ov.borderHWND == 0 {
			hw, _, _ := pCreateWindowExW.Call(
				wsExTopmost|wsExToolWin|wsExLayered|wsExTransp|wsExNoActiv,
				uintptr(unsafe.Pointer(utf16Ptr(borderClassName))),
				0,
				wsPopup,
				0, 0, 10, 10,
				0, 0, hInst, 0,
			)
			ov.borderHWND = hw
			om.app.state.RegisterOwnWindow(hw)
		}
		pad := 2
		isMax := isWindowMaximized(st.HWND)
		if isMax {
			pad = 0
		}
		bw := int(r.Right-r.Left) + pad*2
		bh := int(r.Bottom-r.Top) + pad*2
		if isMax {
			monBottom := int(getMonitorBottomAt(point{X: (r.Left + r.Right) / 2, Y: (r.Top + r.Bottom) / 2}))
			if monBottom > 0 && int(r.Top)+bh >= monBottom-2 {
				bh = monBottom - 2 - int(r.Top)
			}
		}
		needRedraw := ov.lastRect != r || ov.lastGhost != st.Ghost
		if needRedraw && ov.borderHWND != 0 && bw > 8 && bh > 8 {
			bmp := renderBorderBitmap(bw, bh, st.Ghost)
			updateLayeredFromNRGBA(ov.borderHWND, bmp, image.Pt(int(r.Left)-pad, int(r.Top)-pad), 255)
		}
		if ov.borderHWND != 0 {
			_, _, _ = pSetWindowPos.Call(ov.borderHWND, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate|swpShowWindow)
		}
	} else if ov.borderHWND != 0 {
		_, _, _ = pShowWindow.Call(ov.borderHWND, swHide)
	}

	// 2. Clickable Ghost control capsule (NOT WS_EX_TRANSPARENT so user can always un-ghost or adjust opacity)
	if om.app.cfg.ShowCapsule {
		if ov.capsuleHWND == 0 {
			hw, _, _ := pCreateWindowExW.Call(
				wsExTopmost|wsExToolWin|wsExLayered|wsExNoActiv,
				uintptr(unsafe.Pointer(utf16Ptr(capsuleClassName))),
				0,
				wsPopup,
				0, 0, 10, 10,
				0, 0, hInst, 0,
			)
			ov.capsuleHWND = hw
			om.app.state.RegisterOwnWindow(hw)
			om.byCap[hw] = ov
		}
		if ov.scale != scale || ov.layout.Width == 0 {
			ov.scale = scale
			ov.layout = computeCapsuleLayout(scale)
		}
		capX := int(r.Right) - ov.layout.PillRect.Max.X - 6
		capY := int(r.Top) - ov.layout.PillRect.Dy() - 4
		if capY < 4 {
			capY = int(r.Top) + 6
			// Avoid overlapping standard Windows caption buttons (- [] x) when tucked inside titlebar
			capX = int(r.Right) - ov.layout.PillRect.Max.X - 150
		}
		if capX < 4 {
			capX = 4
		}

		needRedraw := ov.lastRect != r || ov.lastGhost != st.Ghost || ov.lastOpacity != st.OpacityPercent
		if needRedraw && ov.capsuleHWND != 0 {
			bmp := renderCapsuleBitmap(st, ov.layout, ov.scale, ov.lastHover)
			updateLayeredFromNRGBA(ov.capsuleHWND, bmp, image.Pt(capX, capY), 255)
		}
		if ov.capsuleHWND != 0 {
			_, _, _ = pSetWindowPos.Call(ov.capsuleHWND, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate|swpShowWindow)
		}
	} else if ov.capsuleHWND != 0 {
		_, _, _ = pShowWindow.Call(ov.capsuleHWND, swHide)
	}

	ov.lastRect = r
	ov.lastGhost = st.Ghost
	ov.lastOpacity = st.OpacityPercent
}

func (ov *targetOverlay) redrawCapsule(st *TrackedState) {
	if ov == nil || ov.capsuleHWND == 0 || st == nil {
		return
	}
	r, ok := getWindowExtendedRect(ov.targetHWND)
	if !ok {
		return
	}
	capX := int(r.Right) - ov.layout.PillRect.Max.X - 6
	capY := int(r.Top) - ov.layout.PillRect.Dy() - 4
	if capY < 4 {
		capY = int(r.Top) + 6
		capX = int(r.Right) - ov.layout.PillRect.Max.X - 150
	}
	if capX < 4 {
		capX = 4
	}
	bmp := renderCapsuleBitmap(st, ov.layout, ov.scale, ov.lastHover)
	updateLayeredFromNRGBA(ov.capsuleHWND, bmp, image.Pt(capX, capY), 255)
}

func borderWndProc(hwnd uintptr, umsg uint32, wparam, lparam uintptr) uintptr {
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(umsg), wparam, lparam)
	return r
}

func capsuleWndProc(hwnd uintptr, umsg uint32, wparam, lparam uintptr) uintptr {
	app := activeApp
	if app == nil || app.overlays == nil {
		r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(umsg), wparam, lparam)
		return r
	}
	ov := app.overlays.byCap[hwnd]
	if ov == nil {
		r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(umsg), wparam, lparam)
		return r
	}

	switch umsg {
	case wmMouseMove:
		pt := image.Pt(loword(lparam), hiword(lparam))
		hov := hitTestCapsule(ov.layout, pt)
		tme := trackMouseEventStruct{
			CbSize:    uint32(unsafe.Sizeof(trackMouseEventStruct{})),
			DwFlags:   tmeLeave,
			HwndTrack: hwnd,
		}
		_, _, _ = pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
		if hov != ov.lastHover {
			ov.lastHover = hov
			if st, ok := app.state.Get(ov.targetHWND); ok {
				ov.redrawCapsule(st)
			}
		}
		return 0

	case wmMouseLeave:
		if ov.lastHover != "" {
			ov.lastHover = ""
			if st, ok := app.state.Get(ov.targetHWND); ok {
				ov.redrawCapsule(st)
			}
		}
		return 0

	case wmSetCursor:
		curID := uintptr(idcArrow)
		if ov.lastHover != "" {
			curID = idcHand
		}
		c, _, _ := pLoadCursorW.Call(0, curID)
		_, _, _ = pSetCursor.Call(c)
		return 1

	case wmLButtonUp:
		pt := image.Pt(loword(lparam), hiword(lparam))
		btn := hitTestCapsule(ov.layout, pt)
		switch btn {
		case "minus":
			_, _ = app.state.StepOpacity(ov.targetHWND, -app.cfg.OpacityStep)
		case "plus":
			_, _ = app.state.StepOpacity(ov.targetHWND, app.cfg.OpacityStep)
		case "pct":
			_, _ = app.state.SetOpacity(ov.targetHWND, 100)
		case "ghost":
			if st, ok := app.state.Get(ov.targetHWND); ok {
				_, _ = app.state.SetGhost(ov.targetHWND, !st.Ghost, app.cfg.GhostOpacity)
			}
		case "close":
			app.state.Restore(ov.targetHWND)
		}
		app.overlays.SyncAll()
		return 0
	}

	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(umsg), wparam, lparam)
	return r
}

func hitTestCapsule(cl capsuleLayout, pt image.Point) string {
	for _, b := range cl.Buttons {
		if pt.In(b.Rect) {
			return b.ID
		}
	}
	return ""
}
