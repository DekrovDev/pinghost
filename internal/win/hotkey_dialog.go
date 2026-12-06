//go:build windows

package win

import (
	"fmt"
	"syscall"
	"unsafe"

	"github.com/DekrovDev/pinghost/internal/config"
)

const hotkeyDlgClassName = "PinGhostHotkeyDialogClass"

type hotkeyDialogState struct {
	label     string
	mods      uint32
	vk        uint32
	labelHWND uintptr
	boxHWND   uintptr
	okHWND    uintptr
	cancelHW  uintptr
	font      uintptr
	bgBrush   uintptr
	boxBrush  uintptr
	done      bool
	accepted  bool
}

var activeHKDlg *hotkeyDialogState

// showHotkeyDialog opens a dark DekShot-styled Win32 modal to capture a new hotkey combo.
func showHotkeyDialog(ownerHWND uintptr, titleLabel, current string) (string, bool) {
	curMods, curVK, _ := config.ParseHotkey(current)
	st := &hotkeyDialogState{
		label: titleLabel,
		mods:  curMods,
		vk:    curVK,
	}
	activeHKDlg = st
	defer func() { activeHKDlg = nil }()

	hInst, _, _ := pGetModuleHandleW.Call(0)
	arrow, _, _ := pLoadCursorW.Call(0, idcArrow)
	st.bgBrush, _, _ = pCreateSolidBrush.Call(0x001B1717)  // #17171b
	st.boxBrush, _, _ = pCreateSolidBrush.Call(0x00231F1F) // #1f1f23
	defer func() {
		if st.bgBrush != 0 {
			_, _, _ = pDeleteObject.Call(st.bgBrush)
		}
		if st.boxBrush != 0 {
			_, _, _ = pDeleteObject.Call(st.boxBrush)
		}
		if st.font != 0 {
			_, _, _ = pDeleteObject.Call(st.font)
		}
	}()

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(hotkeyDlgProc),
		HInstance:     hInst,
		HCursor:       arrow,
		HbrBackground: st.bgBrush,
		LpszClassName: utf16Ptr(hotkeyDlgClassName),
	}
	_, _, _ = pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	w, h := 330, 165
	var r rect
	_, _, _ = pGetWindowRect.Call(ownerHWND, uintptr(unsafe.Pointer(&r)))
	x := int(r.Left) + 120
	y := int(r.Top) + 120
	if x < 100 {
		x = 320
	}
	if y < 100 {
		y = 220
	}

	dlg, _, _ := pCreateWindowExW.Call(
		wsExTopmost|wsExToolWin,
		uintptr(unsafe.Pointer(utf16Ptr(hotkeyDlgClassName))),
		uintptr(unsafe.Pointer(utf16Ptr("PinGhost — "+titleLabel))),
		wsPopup|wsCaption|wsSysMenu|wsVisible,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		ownerHWND, 0, hInst, 0,
	)
	if dlg == 0 {
		return current, false
	}

	st.font, _, _ = pCreateFontW.Call(15, 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(utf16Ptr("Segoe UI"))))

	st.labelHWND, _, _ = pCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(utf16Ptr("STATIC"))),
		uintptr(unsafe.Pointer(utf16Ptr(fmt.Sprintf("Press new %s shortcut (Esc to clear):", titleLabel)))),
		wsChild|wsVisible,
		16, 14, 290, 20, dlg, 101, hInst, 0,
	)
	st.boxHWND, _, _ = pCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(utf16Ptr("STATIC"))),
		uintptr(unsafe.Pointer(utf16Ptr(config.FormatHotkey(st.mods, st.vk)))),
		wsChild|wsVisible|wsBorder|0x01|0x200, // SS_CENTER | SS_CENTERIMAGE
		16, 44, 290, 32, dlg, 102, hInst, 0,
	)
	st.okHWND, _, _ = pCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
		uintptr(unsafe.Pointer(utf16Ptr("Save"))),
		wsChild|wsVisible|0x01, // BS_DEFPUSHBUTTON
		146, 90, 76, 28, dlg, 1, hInst, 0,
	)
	st.cancelHW, _, _ = pCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(utf16Ptr("BUTTON"))),
		uintptr(unsafe.Pointer(utf16Ptr("Cancel"))),
		wsChild|wsVisible,
		230, 90, 76, 28, dlg, 2, hInst, 0,
	)

	for _, child := range []uintptr{st.labelHWND, st.boxHWND, st.okHWND, st.cancelHW} {
		if child != 0 && st.font != 0 {
			_, _, _ = pSendMessageW.Call(child, wmSetFont, st.font, 1)
		}
	}
	_, _, _ = pSetFocus.Call(dlg)

	var m msg
	for !st.done {
		ret, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		_, _, _ = pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		_, _, _ = pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	_, _, _ = pDestroyWindow.Call(dlg)
	if !st.accepted {
		return current, false
	}
	return config.FormatHotkey(st.mods, st.vk), true
}

func hotkeyDlgProc(hwnd uintptr, umsg uint32, wparam, lparam uintptr) uintptr {
	st := activeHKDlg
	if st == nil {
		r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(umsg), wparam, lparam)
		return r
	}
	switch umsg {
	case wmCtlColorStatic:
		hdc := wparam
		_, _, _ = pSetBkMode.Call(hdc, 1)
		_, _, _ = pSetTextColor.Call(hdc, 0x00F0F0EF)
		if lparam == st.boxHWND {
			return st.boxBrush
		}
		return st.bgBrush

	case wmKeyDown, wmSysKeyDown:
		vk := uint32(wparam)
		if vk == 0x1B { // Esc -> clear to "none"
			st.mods = 0
			st.vk = 0
			_, _, _ = pSetWindowTextW.Call(st.boxHWND, uintptr(unsafe.Pointer(utf16Ptr("none"))))
			return 0
		}
		if vk == 0x10 || vk == 0x11 || vk == 0x12 || vk == 0x5B || vk == 0x5C {
			return 0 // modifier-only press
		}
		var mods uint32
		if isKeyDown(0x11) {
			mods |= config.ModControl
		}
		if isKeyDown(0x12) {
			mods |= config.ModAlt
		}
		if isKeyDown(0x10) {
			mods |= config.ModShift
		}
		if isKeyDown(0x5B) || isKeyDown(0x5C) {
			mods |= config.ModWin
		}
		st.mods = mods
		st.vk = vk
		_, _, _ = pSetWindowTextW.Call(st.boxHWND, uintptr(unsafe.Pointer(utf16Ptr(config.FormatHotkey(mods, vk)))))
		return 0

	case wmCommand:
		id := loword(wparam)
		if id == 1 {
			st.accepted = true
			st.done = true
			return 0
		}
		if id == 2 {
			st.accepted = false
			st.done = true
			return 0
		}

	case wmClose:
		st.accepted = false
		st.done = true
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(umsg), wparam, lparam)
	return r
}

func isKeyDown(vk uintptr) bool {
	pGetAsyncKeyState := user32.NewProc("GetAsyncKeyState")
	r, _, _ := pGetAsyncKeyState.Call(vk)
	return (uint16(r) & 0x8000) != 0
}
