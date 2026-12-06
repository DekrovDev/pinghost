//go:build windows

package win

import (
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")

	pSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	pGetDpiForWindow               = user32.NewProc("GetDpiForWindow")
	pRegisterClassExW              = user32.NewProc("RegisterClassExW")
	pCreateWindowExW               = user32.NewProc("CreateWindowExW")
	pDestroyWindow                 = user32.NewProc("DestroyWindow")
	pDefWindowProcW                = user32.NewProc("DefWindowProcW")
	pShowWindow                    = user32.NewProc("ShowWindow")
	pSetWindowPos                  = user32.NewProc("SetWindowPos")
	pGetWindowRect                 = user32.NewProc("GetWindowRect")
	pGetClientRect                 = user32.NewProc("GetClientRect")
	pGetWindowLongPtrW             = user32.NewProc("GetWindowLongPtrW")
	pSetWindowLongPtrW             = user32.NewProc("SetWindowLongPtrW")
	pSetLayeredWindowAttributes    = user32.NewProc("SetLayeredWindowAttributes")
	pGetLayeredWindowAttributes    = user32.NewProc("GetLayeredWindowAttributes")
	pUpdateLayeredWindow           = user32.NewProc("UpdateLayeredWindow")
	pEnumWindows                   = user32.NewProc("EnumWindows")
	pIsWindow                      = user32.NewProc("IsWindow")
	pIsWindowVisible               = user32.NewProc("IsWindowVisible")
	pIsIconic                      = user32.NewProc("IsIconic")
	pIsZoomed                      = user32.NewProc("IsZoomed")
	pFindWindowW                   = user32.NewProc("FindWindowW")
	pGetWindowTextW                = user32.NewProc("GetWindowTextW")
	pGetWindowTextLengthW          = user32.NewProc("GetWindowTextLengthW")
	pGetClassNameW                 = user32.NewProc("GetClassNameW")
	pGetForegroundWindow           = user32.NewProc("GetForegroundWindow")
	pWindowFromPoint               = user32.NewProc("WindowFromPoint")
	pGetAncestor                   = user32.NewProc("GetAncestor")
	pGetWindowThreadProcessId      = user32.NewProc("GetWindowThreadProcessId")
	pSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	pGetMessageW                   = user32.NewProc("GetMessageW")
	pTranslateMessage              = user32.NewProc("TranslateMessage")
	pDispatchMessageW              = user32.NewProc("DispatchMessageW")
	pPostQuitMessage               = user32.NewProc("PostQuitMessage")
	pPostMessageW                  = user32.NewProc("PostMessageW")
	pSetTimer                      = user32.NewProc("SetTimer")
	pKillTimer                     = user32.NewProc("KillTimer")
	pRegisterHotKey                = user32.NewProc("RegisterHotKey")
	pUnregisterHotKey              = user32.NewProc("UnregisterHotKey")
	pGetCursorPos                  = user32.NewProc("GetCursorPos")
	pMonitorFromPoint              = user32.NewProc("MonitorFromPoint")
	pGetMonitorInfoW               = user32.NewProc("GetMonitorInfoW")
	pLoadCursorW                   = user32.NewProc("LoadCursorW")
	pSetCursor                     = user32.NewProc("SetCursor")
	pTrackMouseEvent               = user32.NewProc("TrackMouseEvent")
	pGetDC                         = user32.NewProc("GetDC")
	pReleaseDC                     = user32.NewProc("ReleaseDC")
	pDrawTextW                     = user32.NewProc("DrawTextW")
	pCreatePopupMenu               = user32.NewProc("CreatePopupMenu")
	pAppendMenuW                   = user32.NewProc("AppendMenuW")
	pTrackPopupMenu                = user32.NewProc("TrackPopupMenu")
	pDestroyMenu                   = user32.NewProc("DestroyMenu")
	pCreateIconIndirect            = user32.NewProc("CreateIconIndirect")
	pDestroyIcon                   = user32.NewProc("DestroyIcon")
	pLoadIconW                     = user32.NewProc("LoadIconW")
	pRegisterWindowMessageW        = user32.NewProc("RegisterWindowMessageW")
	pMessageBoxW                   = user32.NewProc("MessageBoxW")
	pSendMessageW                  = user32.NewProc("SendMessageW")
	pGetDialogBaseUnits            = user32.NewProc("GetDialogBaseUnits")
	pSetWindowTextW                = user32.NewProc("SetWindowTextW")
	pSetFocus                      = user32.NewProc("SetFocus")

	pCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	pDeleteDC           = gdi32.NewProc("DeleteDC")
	pCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	pCreateBitmap       = gdi32.NewProc("CreateBitmap")
	pSelectObject       = gdi32.NewProc("SelectObject")
	pDeleteObject       = gdi32.NewProc("DeleteObject")
	pCreateFontW        = gdi32.NewProc("CreateFontW")
	pSetBkMode          = gdi32.NewProc("SetBkMode")
	pSetTextColor       = gdi32.NewProc("SetTextColor")
	pCreateSolidBrush   = gdi32.NewProc("CreateSolidBrush")

	pDwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")
	pShellNotifyIconW      = shell32.NewProc("Shell_NotifyIconW")
	pShellExecuteW         = shell32.NewProc("ShellExecuteW")

	pGetModuleHandleW           = kernel32.NewProc("GetModuleHandleW")
	pCreateMutexW               = kernel32.NewProc("CreateMutexW")
	pCloseHandle                = kernel32.NewProc("CloseHandle")
	pOpenProcess                = kernel32.NewProc("OpenProcess")
	pQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")

	pRegOpenKeyExW  = advapi32.NewProc("RegOpenKeyExW")
	pRegQueryValueW = advapi32.NewProc("RegQueryValueExW")
	pRegSetValueExW = advapi32.NewProc("RegSetValueExW")
	pRegDeleteValW  = advapi32.NewProc("RegDeleteValueW")
	pRegCloseKey    = advapi32.NewProc("RegCloseKey")
)

const (
	wmCreate         = 0x0001
	wmDestroy        = 0x0002
	wmCommand        = 0x0111
	wmTimer          = 0x0113
	wmHotKey         = 0x0312
	wmUser           = 0x0400
	wmMouseMove      = 0x0200
	wmLButtonDown    = 0x0201
	wmLButtonUp      = 0x0202
	wmRButtonUp      = 0x0205
	wmMouseLeave     = 0x02A3
	wmSetCursor      = 0x0020
	wmKeyDown        = 0x0100
	wmSysKeyDown     = 0x0104
	wmClose          = 0x0010
	wmEndSession     = 0x0016
	wmQueryEndSess   = 0x0011
	wmCtlColorStatic = 0x0138
	wmCtlColorBtn    = 0x0135
	wmSetFont        = 0x0030

	wsPopup      = 0x80000000
	wsVisible    = 0x10000000
	wsChild      = 0x40000000
	wsBorder     = 0x00800000
	wsCaption    = 0x00C00000
	wsSysMenu    = 0x00080000
	wsExTopmost  = 0x00000008
	wsExTransp   = 0x00000020
	wsExToolWin  = 0x00000080
	wsExLayered  = 0x00080000
	wsExNoActiv  = 0x08000000

	gwlExStyle = ^uintptr(19) // -20

	hwndTopmost   = ^uintptr(0) // -1
	hwndNoTopmost = ^uintptr(1) // -2

	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	swpFrameChanged = 0x0020
	swpShowWindow   = 0x0040
	swpHideWindow   = 0x0080

	lwaAlpha = 0x00000002
	ulwAlpha = 0x00000002

	swHide       = 0
	swShowNA     = 8
	gaRoot       = 2
	idcArrow     = 32512
	idcHand      = 32649
	tmeLeave     = 0x00000002
	dwmExtBounds = 9
	dwmCloaked   = 14

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002
	nifMsg    = 0x00000001
	nifIcon   = 0x00000002
	nifTip    = 0x00000004

	mfString    = 0x00000000
	mfSeparator = 0x00000800
	mfChecked   = 0x00000008
	mfGrayed    = 0x00000001

	tpmRightAlign = 0x0008
	tpmBottomAlign = 0x0020
	tpmReturnCmd  = 0x0100

	processQueryLimitedInfo = 0x1000
)

type point struct {
	X, Y int32
}

type rect struct {
	Left, Top, Right, Bottom int32
}

type size struct {
	CX, CY int32
}

type blendFunction struct {
	BlendOp             byte
	BlendFlags          byte
	SourceConstantAlpha byte
	AlphaFormat         byte
}

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type msg struct {
	HWND    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

type trackMouseEventStruct struct {
	CbSize      uint32
	DwFlags     uint32
	HwndTrack   uintptr
	DwHoverTime uint32
}

type notifyIconDataW struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
}

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type bitmapInfo struct {
	BmiHeader bitmapInfoHeader
	BmiColors [1]uint32
}

type iconInfo struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
}

func utf16Ptr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func utf16Slice(s string) []uint16 {
	return utf16.Encode([]rune(s))
}

func loword(l uintptr) int {
	return int(int16(uint16(l & 0xFFFF)))
}

func hiword(l uintptr) int {
	return int(int16(uint16((l >> 16) & 0xFFFF)))
}

// EnablePerMonitorDPI enables Per-Monitor V2 DPI awareness on Windows 10/11.
func EnablePerMonitorDPI() {
	_, _, _ = pSetProcessDpiAwarenessContext.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
}

func getWindowScale(hwnd uintptr) float64 {
	if hwnd != 0 {
		dpi, _, _ := pGetDpiForWindow.Call(hwnd)
		if dpi > 0 {
			return float64(dpi) / 96.0
		}
	}
	return 1.0
}

func isWindowValid(hwnd uintptr) bool {
	r, _, _ := pIsWindow.Call(hwnd)
	return r != 0
}

func isWindowVisible(hwnd uintptr) bool {
	r, _, _ := pIsWindowVisible.Call(hwnd)
	return r != 0
}

func isWindowMinimized(hwnd uintptr) bool {
	r, _, _ := pIsIconic.Call(hwnd)
	return r != 0
}

func isWindowMaximized(hwnd uintptr) bool {
	r, _, _ := pIsZoomed.Call(hwnd)
	return r != 0
}

type monitorInfo struct {
	CbSize    uint32
	RcMonitor rect
	RcWork    rect
	DwFlags   uint32
}

func getMonitorBottomAt(pt point) int32 {
	packed := uintptr(uint32(pt.X)) | (uintptr(uint32(pt.Y)) << 32)
	hMon, _, _ := pMonitorFromPoint.Call(packed, 2) // MONITOR_DEFAULTTONEAREST
	if hMon == 0 {
		return 0
	}
	var mi monitorInfo
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	r, _, _ := pGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi)))
	if r == 0 {
		return 0
	}
	return mi.RcMonitor.Bottom
}

func keepTaskbarAboveTopmost() {
	for _, cls := range []string{"Shell_TrayWnd", "Shell_SecondaryTrayWnd"} {
		hw, _, _ := pFindWindowW.Call(uintptr(unsafe.Pointer(utf16Ptr(cls))), 0)
		if hw != 0 {
			_, _, _ = pSetWindowPos.Call(hw, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate|swpShowWindow)
		}
	}
}

func isWindowCloaked(hwnd uintptr) bool {
	var cloaked uint32
	r, _, _ := pDwmGetWindowAttribute.Call(hwnd, dwmCloaked, uintptr(unsafe.Pointer(&cloaked)), unsafe.Sizeof(cloaked))
	return r == 0 && cloaked != 0
}

func getWindowTitle(hwnd uintptr) string {
	n, _, _ := pGetWindowTextLengthW.Call(hwnd)
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n+1)
	pGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf)
}

func getWindowClass(hwnd uintptr) string {
	buf := make([]uint16, 128)
	n, _, _ := pGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func getWindowProcessName(hwnd uintptr) string {
	var pid uint32
	pGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return ""
	}
	h, _, _ := pOpenProcess.Call(processQueryLimitedInfo, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer pCloseHandle.Call(h)
	buf := make([]uint16, 512)
	sz := uint32(len(buf))
	r, _, _ := pQueryFullProcessImageNameW.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&sz)))
	if r == 0 || sz == 0 {
		return ""
	}
	full := syscall.UTF16ToString(buf[:sz])
	return strings.TrimSuffix(filepath.Base(full), filepath.Ext(full))
}

func getWindowExStyle(hwnd uintptr) uint32 {
	v, _, _ := pGetWindowLongPtrW.Call(hwnd, gwlExStyle)
	return uint32(v)
}

func setWindowExStyle(hwnd uintptr, style uint32) {
	_, _, _ = pSetWindowLongPtrW.Call(hwnd, gwlExStyle, uintptr(style))
}

func getWindowExtendedRect(hwnd uintptr) (rect, bool) {
	var r rect
	hr, _, _ := pDwmGetWindowAttribute.Call(hwnd, dwmExtBounds, uintptr(unsafe.Pointer(&r)), unsafe.Sizeof(r))
	if hr == 0 && r.Right > r.Left && r.Bottom > r.Top {
		return r, true
	}
	ok, _, _ := pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r, ok != 0 && r.Right > r.Left && r.Bottom > r.Top
}

func getRootWindowAtPoint(pt point) uintptr {
	// Packing POINT into LPARAM/arg on 64-bit Windows: (y << 32) | uint32(x)
	packed := uintptr(uint32(pt.X)) | (uintptr(uint32(pt.Y)) << 32)
	hw, _, _ := pWindowFromPoint.Call(packed)
	if hw == 0 {
		return 0
	}
	root, _, _ := pGetAncestor.Call(hw, gaRoot)
	if root != 0 {
		return root
	}
	return hw
}

func getWindowAlpha(hwnd uintptr) (uint8, bool) {
	var key uint32
	var alpha uint8
	var flags uint32
	r, _, _ := pGetLayeredWindowAttributes.Call(
		hwnd,
		uintptr(unsafe.Pointer(&key)),
		uintptr(unsafe.Pointer(&alpha)),
		uintptr(unsafe.Pointer(&flags)),
	)
	if r == 0 {
		return 255, false
	}
	if flags&lwaAlpha == 0 {
		return 255, false
	}
	return alpha, true
}
