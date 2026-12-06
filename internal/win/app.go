//go:build windows

package win

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/DekrovDev/pinghost/internal/config"
)

const (
	wmTrayIcon    = wmUser + 10
	trayIconID    = 1
	timerSyncID   = 101
	hkPinID       = 1
	hkGhostID     = 2
	hkOpUpID      = 3
	hkOpDownID    = 4
	hkRestoreID   = 5

	menuPinActive  = 1001
	menuGhostUnder = 1002
	menuRestoreAll = 1003
	menuShowBorder = 1004
	menuShowCap    = 1005
	menuHKPin      = 1006
	menuHKGhost    = 1007
	menuOpenCfg    = 1008
	menuAutostart  = 1009
	menuExit       = 1010
	menuWinBase    = 1200

	hkeyCurrentUser = uintptr(0x80000001)
	keyRead         = 0x20019
	keySetValue     = 0x0002
	regSZ           = 1
	runRegSubKey    = `Software\Microsoft\Windows\CurrentVersion\Run`
	runRegValName   = "PinGhost"
)

// App owns the host message window, tray icon, global hotkeys, StateManager, and OverlayManager.
type App struct {
	cfg            config.Config
	cfgPath        string
	hostHWND       uintptr
	trayIcon       uintptr
	trayAdded      bool
	taskbarMsg     uint32
	state          *StateManager
	overlays       *OverlayManager
	menuMap        map[int]uintptr
	lastActiveHWND uintptr
	hkErrors       map[uintptr]bool
	taskbarYield   bool
}

var activeApp *App

// RunApp launches the PinGhost tray application and blocks on the Win32 message loop.
func RunApp(cfg config.Config, cfgPath string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	EnablePerMonitorDPI()

	mutexHandle, _, mutexErr := pCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(utf16Ptr("Local\\PinGhostInstanceMutex"))))
	if mutexHandle != 0 {
		defer pCloseHandle.Call(mutexHandle)
		if errno, ok := mutexErr.(syscall.Errno); ok && errno == 183 {
			return nil
		}
	}

	app := &App{
		cfg:      cfg,
		cfgPath:  cfgPath,
		state:    NewStateManager(),
		menuMap:  make(map[int]uintptr),
		hkErrors: make(map[uintptr]bool),
	}
	app.overlays = newOverlayManager(app)
	activeApp = app
	defer func() {
		app.cleanup()
		activeApp = nil
	}()

	hInst, _, _ := pGetModuleHandleW.Call(0)
	app.trayIcon = createPinGhostTrayIcon()
	if app.trayIcon == 0 {
		app.trayIcon, _, _ = pLoadIconW.Call(0, 32512)
	} else {
		defer pDestroyIcon.Call(app.trayIcon)
	}

	hostCls := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(hostWndProc),
		HInstance:     hInst,
		HIcon:         app.trayIcon,
		HIconSm:       app.trayIcon,
		LpszClassName: utf16Ptr("PinGhostHostClass"),
	}
	_, _, _ = pRegisterClassExW.Call(uintptr(unsafe.Pointer(&hostCls)))

	app.hostHWND, _, _ = pCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(utf16Ptr("PinGhostHostClass"))),
		uintptr(unsafe.Pointer(utf16Ptr("PinGhost"))),
		0,
		0, 0, 0, 0,
		0, 0, hInst, 0,
	)
	if app.hostHWND == 0 {
		return fmt.Errorf("failed to create PinGhost host window")
	}
	app.state.RegisterOwnWindow(app.hostHWND)

	tm, _, _ := pRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(utf16Ptr("TaskbarCreated"))))
	app.taskbarMsg = uint32(tm)

	app.addTrayIcon()
	app.registerAllHotkeys()
	_, _, _ = pSetTimer.Call(app.hostHWND, timerSyncID, 120, 0)

	var m msg
	for {
		ret, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		_, _, _ = pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		_, _, _ = pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	return nil
}

func (a *App) cleanup() {
	if a.hostHWND != 0 {
		_, _, _ = pKillTimer.Call(a.hostHWND, timerSyncID)
		a.unregisterAllHotkeys()
		a.removeTrayIcon()
	}
	if a.overlays != nil {
		a.overlays.DestroyAll()
	}
	if a.state != nil {
		a.state.RestoreAll()
	}
}

func (a *App) registerAllHotkeys() {
	a.unregisterAllHotkeys()
	a.hkErrors = make(map[uintptr]bool)
	reg := func(id uintptr, spec string) {
		mods, vk, err := config.ParseHotkey(spec)
		if err == nil && vk != 0 {
			r, _, _ := pRegisterHotKey.Call(a.hostHWND, id, uintptr(mods), uintptr(vk))
			if r == 0 {
				a.hkErrors[id] = true
			}
		}
	}
	reg(hkPinID, a.cfg.HotkeyPin)
	reg(hkGhostID, a.cfg.HotkeyGhost)
	reg(hkOpUpID, a.cfg.HotkeyOpacityUp)
	reg(hkOpDownID, a.cfg.HotkeyOpacityDown)
	reg(hkRestoreID, a.cfg.HotkeyRestoreAll)
}

func (a *App) unregisterAllHotkeys() {
	for _, id := range []uintptr{hkPinID, hkGhostID, hkOpUpID, hkOpDownID, hkRestoreID} {
		_, _, _ = pUnregisterHotKey.Call(a.hostHWND, id)
	}
}

func (a *App) findGhostedWindowAtCursor() uintptr {
	var pt point
	_, _, _ = pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	list := a.state.TrackedList()
	for i := len(list) - 1; i >= 0; i-- {
		st := list[i]
		if !st.Ghost || !isWindowValid(st.HWND) || isWindowMinimized(st.HWND) {
			continue
		}
		if r, ok := getWindowExtendedRect(st.HWND); ok {
			if pt.X >= r.Left && pt.X <= r.Right && pt.Y >= r.Top && pt.Y <= r.Bottom {
				return st.HWND
			}
		}
	}
	return 0
}

func (a *App) resolveTargetWindow(preferTracked bool, fromMenu bool) uintptr {
	if preferTracked {
		// WindowFromPoint skips WS_EX_TRANSPARENT windows, so check tracked Ghost bounding rects first.
		if ghostHW := a.findGhostedWindowAtCursor(); ghostHW != 0 {
			return ghostHW
		}
		var pt point
		_, _, _ = pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		if under := getRootWindowAtPoint(pt); a.state.CanTargetWindow(under) {
			if _, ok := a.state.Get(under); ok {
				return under
			}
		}
	}
	if !fromMenu {
		fg, _, _ := pGetForegroundWindow.Call()
		if a.state.CanTargetWindow(fg) {
			return fg
		}
	}
	if a.lastActiveHWND != 0 && a.state.CanTargetWindow(a.lastActiveHWND) {
		return a.lastActiveHWND
	}
	if !fromMenu {
		var pt point
		_, _, _ = pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		if under := getRootWindowAtPoint(pt); a.state.CanTargetWindow(under) {
			return under
		}
	}
	if preferTracked {
		list := a.state.TrackedList()
		if len(list) > 0 {
			return list[len(list)-1].HWND
		}
	}
	return 0
}

func (a *App) handleHotkey(id uintptr, fromMenu bool) {
	switch id {
	case hkPinID:
		hw := a.resolveTargetWindow(false, fromMenu)
		if hw == 0 {
			return
		}
		curPin := false
		if st, ok := a.state.Get(hw); ok {
			curPin = st.Pinned
		} else {
			curPin = getWindowExStyle(hw)&wsExTopmost != 0
		}
		_, _ = a.state.SetPin(hw, !curPin)
		a.overlays.SyncAll()

	case hkGhostID:
		hw := a.resolveTargetWindow(true, fromMenu)
		if hw == 0 {
			return
		}
		curGhost := false
		if st, ok := a.state.Get(hw); ok {
			curGhost = st.Ghost
		}
		_, _ = a.state.SetGhost(hw, !curGhost, a.cfg.GhostOpacity)
		a.overlays.SyncAll()

	case hkOpUpID:
		hw := a.resolveTargetWindow(true, fromMenu)
		if hw == 0 {
			return
		}
		_, _ = a.state.StepOpacity(hw, a.cfg.OpacityStep)
		a.overlays.SyncAll()

	case hkOpDownID:
		hw := a.resolveTargetWindow(true, fromMenu)
		if hw == 0 {
			return
		}
		_, _ = a.state.StepOpacity(hw, -a.cfg.OpacityStep)
		a.overlays.SyncAll()

	case hkRestoreID:
		a.state.RestoreAll()
		a.overlays.SyncAll()
	}
}

func (a *App) syncTaskbarYield() {
	tracked := a.state.TrackedList()
	hasMax := false
	for _, st := range tracked {
		if st.Pinned && isWindowValid(st.HWND) && isWindowMaximized(st.HWND) {
			hasMax = true
			break
		}
	}
	if !hasMax {
		a.taskbarYield = false
		return
	}
	var pt point
	_, _, _ = pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	monBottom := getMonitorBottomAt(pt)
	if monBottom <= 0 {
		return
	}

	shouldYield := pt.Y >= monBottom-6 || (a.taskbarYield && pt.Y >= monBottom-64)
	if shouldYield == a.taskbarYield {
		return
	}
	a.taskbarYield = shouldYield
	for _, st := range tracked {
		if !st.Pinned || !isWindowValid(st.HWND) || !isWindowMaximized(st.HWND) {
			continue
		}
		if shouldYield {
			_, _, _ = pSetWindowPos.Call(st.HWND, hwndNoTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
		} else {
			_, _, _ = pSetWindowPos.Call(st.HWND, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
		}
	}
	if shouldYield {
		keepTaskbarAboveTopmost()
	}
}

func hostWndProc(hwnd uintptr, umsg uint32, wparam, lparam uintptr) uintptr {
	app := activeApp
	if app != nil && app.taskbarMsg != 0 && umsg == app.taskbarMsg {
		app.trayAdded = false
		app.addTrayIcon()
		return 0
	}
	switch umsg {
	case wmHotKey:
		if app != nil {
			app.handleHotkey(wparam, false)
		}
		return 0

	case wmTimer:
		if app != nil && wparam == timerSyncID {
			if fg, _, _ := pGetForegroundWindow.Call(); app.state.CanTargetWindow(fg) {
				app.lastActiveHWND = fg
			}
			app.syncTaskbarYield()
			app.overlays.SyncAll()
		}
		return 0

	case wmTrayIcon:
		if app != nil && (lparam == wmRButtonUp || lparam == wmLButtonUp) {
			app.showTrayMenu()
		}
		return 0

	case wmQueryEndSess, wmEndSession:
		if app != nil {
			app.cleanup()
		}
		return 1

	case wmDestroy:
		_, _, _ = pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(umsg), wparam, lparam)
	return r
}

func (a *App) addTrayIcon() {
	if a.hostHWND == 0 || a.trayAdded {
		return
	}
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(notifyIconDataW{}))
	nid.HWnd = a.hostHWND
	nid.UID = trayIconID
	nid.UFlags = nifMsg | nifIcon | nifTip
	nid.UCallbackMessage = wmTrayIcon
	nid.HIcon = a.trayIcon
	tip := utf16Slice("PinGhost — Always-on-Top, Opacity & Click-Through")
	copy(nid.SzTip[:len(nid.SzTip)-1], tip)
	r, _, _ := pShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	a.trayAdded = r != 0
}

func (a *App) removeTrayIcon() {
	if !a.trayAdded || a.hostHWND == 0 {
		return
	}
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(notifyIconDataW{}))
	nid.HWnd = a.hostHWND
	nid.UID = trayIconID
	_, _, _ = pShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	a.trayAdded = false
}

func (a *App) showTrayMenu() {
	menu, _, _ := pCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer pDestroyMenu.Call(menu)

	appendStr := func(flags uintptr, id uintptr, text string) {
		_, _, _ = pAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(utf16Ptr(text))))
	}

	hkLabel := func(id uintptr, spec string) string {
		if a.hkErrors[id] {
			return spec + " (conflict!)"
		}
		return spec
	}
	appendStr(mfString, menuPinActive, fmt.Sprintf("Pin Active Window (%s)", hkLabel(hkPinID, a.cfg.HotkeyPin)))
	appendStr(mfString, menuGhostUnder, fmt.Sprintf("Toggle Ghost Mode (%s)", hkLabel(hkGhostID, a.cfg.HotkeyGhost)))

	tracked := a.state.TrackedList()
	a.menuMap = make(map[int]uintptr, len(tracked))
	if len(tracked) > 0 {
		_, _, _ = pAppendMenuW.Call(menu, mfSeparator, 0, 0)
		for i, st := range tracked {
			title := st.Title
			if len(title) > 36 {
				title = title[:33] + "..."
			}
			if title == "" {
				title = st.Process
			}
			cmdID := menuWinBase + i
			a.menuMap[cmdID] = st.HWND
			appendStr(mfString, uintptr(cmdID), fmt.Sprintf("Restore: %s [%s]", title, FormatStateBadge(st)))
		}
		appendStr(mfString, menuRestoreAll, fmt.Sprintf("Restore All (%s)", a.cfg.HotkeyRestoreAll))
	} else {
		_, _, _ = pAppendMenuW.Call(menu, mfSeparator, 0, 0)
		appendStr(mfString|mfGrayed, 0, "No pinned or ghost windows")
	}

	_, _, _ = pAppendMenuW.Call(menu, mfSeparator, 0, 0)
	borderFlags := uintptr(mfString)
	if a.cfg.ShowBorder {
		borderFlags |= mfChecked
	}
	appendStr(borderFlags, menuShowBorder, "Show Hairline Border")

	capFlags := uintptr(mfString)
	if a.cfg.ShowCapsule {
		capFlags |= mfChecked
	}
	appendStr(capFlags, menuShowCap, "Show Floating Capsule")

	appendStr(mfString, menuHKPin, fmt.Sprintf("Change Pin Hotkey (%s)...", a.cfg.HotkeyPin))
	appendStr(mfString, menuHKGhost, fmt.Sprintf("Change Ghost Hotkey (%s)...", a.cfg.HotkeyGhost))

	_, _, _ = pAppendMenuW.Call(menu, mfSeparator, 0, 0)
	appendStr(mfString, menuOpenCfg, "Open config.json")
	autoFlags := uintptr(mfString)
	if isAutostartEnabled() {
		autoFlags |= mfChecked
	}
	appendStr(autoFlags, menuAutostart, "Start with Windows")
	_, _, _ = pAppendMenuW.Call(menu, mfSeparator, 0, 0)
	appendStr(mfString, menuExit, "Exit (Restore All)")

	var pt point
	_, _, _ = pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = pSetForegroundWindow.Call(a.hostHWND)
	cmd, _, _ := pTrackPopupMenu.Call(menu, tpmRightAlign|tpmBottomAlign|tpmReturnCmd, uintptr(pt.X), uintptr(pt.Y), 0, a.hostHWND, 0)
	a.handleMenuCommand(int(cmd))
}

func (a *App) handleMenuCommand(cmd int) {
	if cmd == 0 {
		return
	}
	if hw, ok := a.menuMap[cmd]; ok {
		a.state.Restore(hw)
		a.overlays.SyncAll()
		return
	}
	switch cmd {
	case menuPinActive:
		a.handleHotkey(hkPinID, true)
	case menuGhostUnder:
		a.handleHotkey(hkGhostID, true)
	case menuRestoreAll:
		a.handleHotkey(hkRestoreID, true)
	case menuShowBorder:
		a.cfg.ShowBorder = !a.cfg.ShowBorder
		_ = config.Save(a.cfgPath, a.cfg)
		a.overlays.SyncAll()
	case menuShowCap:
		a.cfg.ShowCapsule = !a.cfg.ShowCapsule
		_ = config.Save(a.cfgPath, a.cfg)
		a.overlays.SyncAll()
	case menuHKPin:
		if next, ok := showHotkeyDialog(a.hostHWND, "Pin Hotkey", a.cfg.HotkeyPin); ok {
			a.cfg.HotkeyPin = next
			_ = config.Save(a.cfgPath, a.cfg)
			a.registerAllHotkeys()
		}
	case menuHKGhost:
		if next, ok := showHotkeyDialog(a.hostHWND, "Ghost Hotkey", a.cfg.HotkeyGhost); ok {
			a.cfg.HotkeyGhost = next
			_ = config.Save(a.cfgPath, a.cfg)
			a.registerAllHotkeys()
		}
	case menuOpenCfg:
		_ = config.Save(a.cfgPath, a.cfg)
		_, _, _ = pShellExecuteW.Call(0, uintptr(unsafe.Pointer(utf16Ptr("open"))), uintptr(unsafe.Pointer(utf16Ptr(a.cfgPath))), 0, 0, 1)
	case menuAutostart:
		_ = setAutostart(!isAutostartEnabled())
	case menuExit:
		a.cleanup()
		_, _, _ = pPostQuitMessage.Call(0)
	}
}

func isAutostartEnabled() bool {
	var hKey uintptr
	r, _, _ := pRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(utf16Ptr(runRegSubKey))), 0, keyRead, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 {
		return false
	}
	defer pRegCloseKey.Call(hKey)
	var typ, sz uint32
	r2, _, _ := pRegQueryValueW.Call(hKey, uintptr(unsafe.Pointer(utf16Ptr(runRegValName))), 0, uintptr(unsafe.Pointer(&typ)), 0, uintptr(unsafe.Pointer(&sz)))
	return r2 == 0 && sz > 0
}

func setAutostart(enable bool) error {
	var hKey uintptr
	r, _, _ := pRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(utf16Ptr(runRegSubKey))), 0, keySetValue, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 {
		return fmt.Errorf("RegOpenKeyExW failed: %d", r)
	}
	defer pRegCloseKey.Call(hKey)
	if !enable {
		_, _, _ = pRegDeleteValW.Call(hKey, uintptr(unsafe.Pointer(utf16Ptr(runRegValName))))
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(exe)
	if err != nil {
		abs = exe
	}
	val := fmt.Sprintf("%q", abs)
	u16 := syscall.StringToUTF16(val)
	_, _, _ = pRegSetValueExW.Call(
		hKey,
		uintptr(unsafe.Pointer(utf16Ptr(runRegValName))),
		0,
		regSZ,
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)*2),
	)
	return nil
}

// createPinGhostTrayIcon draws a 16x16 DekShot-style dark matte #17171b tray icon with a silver-pearl pin/ghost ring.
func createPinGhostTrayIcon() uintptr {
	const sz = 16
	screenDC, _, _ := pGetDC.Call(0)
	memDC, _, _ := pCreateCompatibleDC.Call(screenDC)
	_, _, _ = pReleaseDC.Call(0, screenDC)
	if memDC == 0 {
		return 0
	}
	defer pDeleteDC.Call(memDC)

	bmi := bitmapInfo{
		BmiHeader: bitmapInfoHeader{
			BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
			BiWidth:       sz,
			BiHeight:      -sz,
			BiPlanes:      1,
			BiBitCount:    32,
			BiCompression: 0,
		},
	}
	var bits unsafe.Pointer
	hColor, _, _ := pCreateDIBSection.Call(memDC, uintptr(unsafe.Pointer(&bmi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hColor == 0 || bits == nil {
		return 0
	}
	defer pDeleteObject.Call(hColor)

	px := unsafe.Slice((*byte)(bits), sz*sz*4)
	for y := 0; y < sz; y++ {
		for x := 0; x < sz; x++ {
			off := (y*sz + x) * 4
			// Dark matte #17171b base with 1px hairline #464650 border
			if x == 0 || x == sz-1 || y == 0 || y == sz-1 {
				if (x == 0 || x == sz-1) && (y == 0 || y == sz-1) {
					px[off], px[off+1], px[off+2], px[off+3] = 0, 0, 0, 0
					continue
				}
				px[off], px[off+1], px[off+2], px[off+3] = 80, 70, 70, 255
				continue
			}
			px[off], px[off+1], px[off+2], px[off+3] = 27, 23, 23, 255
		}
	}
	// Draw crisp silver-pearl inner frame + ghost center dot
	setPx := func(x, y int, r, g, b uint8) {
		if x < 1 || x >= sz-1 || y < 1 || y >= sz-1 {
			return
		}
		off := (y*sz + x) * 4
		px[off], px[off+1], px[off+2], px[off+3] = b, g, r, 255
	}
	for i := 4; i <= 11; i++ {
		setPx(i, 4, 235, 238, 245)
		setPx(i, 11, 235, 238, 245)
		setPx(4, i, 235, 238, 245)
		setPx(11, i, 235, 238, 245)
	}
	setPx(7, 7, 147, 197, 253)
	setPx(8, 7, 147, 197, 253)
	setPx(7, 8, 147, 197, 253)
	setPx(8, 8, 147, 197, 253)

	hMask, _, _ := pCreateBitmap.Call(sz, sz, 1, 1, 0)
	if hMask == 0 {
		return 0
	}
	defer pDeleteObject.Call(hMask)

	ii := iconInfo{
		FIcon:    1,
		HbmMask:  hMask,
		HbmColor: hColor,
	}
	icon, _, _ := pCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	return icon
}
