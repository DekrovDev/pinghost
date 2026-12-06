//go:build windows

package win

import (
	"fmt"
	"strconv"
	"strings"
	"syscall"
)

// WindowInfo describes a visible top-level window for CLI listing and tray menus.
type WindowInfo struct {
	HWND         uintptr
	Title        string
	Process      string
	Class        string
	Topmost      bool
	Layered      bool
	ClickThrough bool
	Alpha        uint8
}

// TrackedState stores the original Win32 flags of a window before PinGhost modified it.
type TrackedState struct {
	HWND             uintptr
	Title            string
	Process          string
	OrigExStyle      uint32
	OrigTopmost      bool
	OrigAlpha        uint8
	OrigHasAlpha     bool
	Pinned           bool
	Ghost            bool
	OpacityPercent   int
}

// StateManager tracks modified windows and restores their original styles safely.
type StateManager struct {
	tracked map[uintptr]*TrackedState
	order   []uintptr
	ownHWND map[uintptr]bool
}

// NewStateManager creates an empty window state tracker.
func NewStateManager() *StateManager {
	return &StateManager{
		tracked: make(map[uintptr]*TrackedState),
		ownHWND: make(map[uintptr]bool),
	}
}

// RegisterOwnWindow marks a PinGhost overlay/host HWND so it is never targeted.
func (m *StateManager) RegisterOwnWindow(hwnd uintptr) {
	if hwnd != 0 {
		m.ownHWND[hwnd] = true
	}
}

// UnregisterOwnWindow removes a PinGhost HWND from the exclusion set.
func (m *StateManager) UnregisterOwnWindow(hwnd uintptr) {
	delete(m.ownHWND, hwnd)
}

// IsOwnWindow reports whether hwnd belongs to PinGhost itself.
func (m *StateManager) IsOwnWindow(hwnd uintptr) bool {
	return m.ownHWND[hwnd]
}

// IsProtectedSystemClass returns true for desktop, taskbar, and shell windows that must not be altered.
func IsProtectedSystemClass(className string) bool {
	switch className {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd",
		"Windows.UI.Core.CoreWindow", "MultitaskingViewFrame", "TaskListThumbnailWnd",
		"NotifyIconOverflowWindow", "TopLevelWindowForOverflowXamlIsland":
		return true
	}
	return false
}

// CanTargetWindow checks whether hwnd is a valid, non-system, non-PinGhost top-level window.
func (m *StateManager) CanTargetWindow(hwnd uintptr) bool {
	if hwnd == 0 || m.ownHWND[hwnd] || !isWindowValid(hwnd) {
		return false
	}
	if IsProtectedSystemClass(getWindowClass(hwnd)) {
		return false
	}
	return true
}

// ListVisibleWindows enumerates visible top-level windows (excluding PinGhost and shell chrome).
func (m *StateManager) ListVisibleWindows() []WindowInfo {
	var out []WindowInfo
	cb := syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
		if m.ownHWND[hwnd] || !isWindowVisible(hwnd) || isWindowCloaked(hwnd) {
			return 1
		}
		cls := getWindowClass(hwnd)
		if IsProtectedSystemClass(cls) {
			return 1
		}
		title := strings.TrimSpace(getWindowTitle(hwnd))
		if title == "" {
			return 1
		}
		ex := getWindowExStyle(hwnd)
		alpha := uint8(255)
		if ex&wsExLayered != 0 {
			if a, ok := getWindowAlpha(hwnd); ok {
				alpha = a
			}
		}
		out = append(out, WindowInfo{
			HWND:         hwnd,
			Title:        title,
			Process:      getWindowProcessName(hwnd),
			Class:        cls,
			Topmost:      ex&wsExTopmost != 0,
			Layered:      ex&wsExLayered != 0,
			ClickThrough: ex&wsExTransp != 0,
			Alpha:        alpha,
		})
		return 1
	})
	_, _, _ = pEnumWindows.Call(cb, 0)
	return out
}

// FindWindowByQuery matches a window by hex/dec HWND or case-insensitive substring of title/process.
func (m *StateManager) FindWindowByQuery(query string) (WindowInfo, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return WindowInfo{}, fmt.Errorf("empty target query")
	}
	wins := m.ListVisibleWindows()
	if strings.HasPrefix(strings.ToLower(q), "0x") {
		if v, err := strconv.ParseUint(q[2:], 16, 64); err == nil {
			for _, w := range wins {
				if w.HWND == uintptr(v) {
					return w, nil
				}
			}
		}
	} else if v, err := strconv.ParseUint(q, 10, 64); err == nil {
		for _, w := range wins {
			if w.HWND == uintptr(v) {
				return w, nil
			}
		}
	}

	ql := strings.ToLower(q)
	for _, w := range wins {
		if strings.Contains(strings.ToLower(w.Title), ql) || strings.Contains(strings.ToLower(w.Process), ql) {
			return w, nil
		}
	}
	return WindowInfo{}, fmt.Errorf("no visible window matching %q", query)
}

func (m *StateManager) ensureTracked(hwnd uintptr) (*TrackedState, error) {
	if !m.CanTargetWindow(hwnd) {
		return nil, fmt.Errorf("window 0x%X cannot be targeted", hwnd)
	}
	if st, ok := m.tracked[hwnd]; ok {
		if t := getWindowTitle(hwnd); t != "" {
			st.Title = t
		}
		return st, nil
	}
	ex := getWindowExStyle(hwnd)
	origAlpha, hasAlpha := getWindowAlpha(hwnd)
	curPct := 100
	if hasAlpha {
		curPct = clampOpacityPercent(int(float64(origAlpha)*100.0/255.0 + 0.5))
	}
	st := &TrackedState{
		HWND:           hwnd,
		Title:          getWindowTitle(hwnd),
		Process:        getWindowProcessName(hwnd),
		OrigExStyle:    ex,
		OrigTopmost:    ex&wsExTopmost != 0,
		OrigAlpha:      origAlpha,
		OrigHasAlpha:   hasAlpha,
		Pinned:         ex&wsExTopmost != 0,
		Ghost:          ex&wsExTransp != 0,
		OpacityPercent: curPct,
	}
	m.tracked[hwnd] = st
	m.order = append(m.order, hwnd)
	return st, nil
}

// Get returns tracked state for hwnd if present.
func (m *StateManager) Get(hwnd uintptr) (*TrackedState, bool) {
	st, ok := m.tracked[hwnd]
	return st, ok
}

// TrackedList returns tracked windows in insertion order, pruning closed ones.
func (m *StateManager) TrackedList() []*TrackedState {
	m.PruneDead()
	res := make([]*TrackedState, 0, len(m.order))
	for _, hw := range m.order {
		if st, ok := m.tracked[hw]; ok {
			res = append(res, st)
		}
	}
	return res
}

// PruneDead removes windows that have been closed by the user.
func (m *StateManager) PruneDead() []uintptr {
	var removed []uintptr
	kept := m.order[:0]
	for _, hw := range m.order {
		if isWindowValid(hw) {
			kept = append(kept, hw)
			continue
		}
		delete(m.tracked, hw)
		removed = append(removed, hw)
	}
	m.order = kept
	return removed
}

// SetPin sets or clears Always-on-Top for hwnd.
func (m *StateManager) SetPin(hwnd uintptr, pin bool) (*TrackedState, error) {
	st, err := m.ensureTracked(hwnd)
	if err != nil {
		return nil, err
	}
	st.Pinned = pin
	applyWindowState(st)
	m.cleanupIfNeutral(st)
	return st, nil
}

// SetGhost enables or disables click-through mode and ensures visibility opacity.
func (m *StateManager) SetGhost(hwnd uintptr, ghost bool, defaultOpacity int) (*TrackedState, error) {
	st, err := m.ensureTracked(hwnd)
	if err != nil {
		return nil, err
	}
	st.Ghost = ghost
	if ghost {
		st.Pinned = true
		if st.OpacityPercent >= 95 {
			st.OpacityPercent = clampOpacityPercent(defaultOpacity)
		}
	}
	applyWindowState(st)
	m.cleanupIfNeutral(st)
	return st, nil
}

// SetOpacity sets window opacity percent (15..100).
func (m *StateManager) SetOpacity(hwnd uintptr, percent int) (*TrackedState, error) {
	st, err := m.ensureTracked(hwnd)
	if err != nil {
		return nil, err
	}
	st.OpacityPercent = clampOpacityPercent(percent)
	applyWindowState(st)
	m.cleanupIfNeutral(st)
	return st, nil
}

// StepOpacity adjusts opacity by delta (-50..+50).
func (m *StateManager) StepOpacity(hwnd uintptr, delta int) (*TrackedState, error) {
	st, err := m.ensureTracked(hwnd)
	if err != nil {
		return nil, err
	}
	st.OpacityPercent = clampOpacityPercent(st.OpacityPercent + delta)
	applyWindowState(st)
	m.cleanupIfNeutral(st)
	return st, nil
}

// Restore reverts hwnd to its exact original Win32 styles and opacity.
func (m *StateManager) Restore(hwnd uintptr) {
	st, ok := m.tracked[hwnd]
	if !ok {
		return
	}
	if isWindowValid(hwnd) {
		if st.OrigHasAlpha {
			_, _, _ = pSetLayeredWindowAttributes.Call(hwnd, 0, uintptr(st.OrigAlpha), lwaAlpha)
		} else if st.OrigExStyle&wsExLayered != 0 {
			_, _, _ = pSetLayeredWindowAttributes.Call(hwnd, 0, 255, lwaAlpha)
		}
		setWindowExStyle(hwnd, st.OrigExStyle)
		insertAfter := hwndNoTopmost
		if st.OrigTopmost {
			insertAfter = hwndTopmost
		}
		_, _, _ = pSetWindowPos.Call(hwnd, insertAfter, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	}
	delete(m.tracked, hwnd)
	for i, id := range m.order {
		if id == hwnd {
			m.order = append(m.order[:i], m.order[i+1:]...)
			break
		}
	}
}

// RestoreAll reverts every tracked window back to its original state.
func (m *StateManager) RestoreAll() {
	list := make([]uintptr, len(m.order))
	copy(list, m.order)
	for _, hw := range list {
		m.Restore(hw)
	}
}

func (m *StateManager) cleanupIfNeutral(st *TrackedState) {
	if !st.Pinned && !st.Ghost && st.OpacityPercent == 100 && !st.OrigTopmost && !st.OrigHasAlpha {
		m.Restore(st.HWND)
	}
}

func applyWindowState(st *TrackedState) {
	if !isWindowValid(st.HWND) {
		return
	}
	ex := getWindowExStyle(st.HWND)
	needLayered := st.OpacityPercent < 100 || st.Ghost || (st.OrigExStyle&wsExLayered != 0)
	if needLayered {
		ex |= wsExLayered
	} else {
		ex &^= wsExLayered
	}
	if st.Ghost {
		ex |= wsExTransp
	} else {
		ex &^= wsExTransp
	}
	setWindowExStyle(st.HWND, ex)

	if needLayered {
		alpha := opacityPercentToByte(st.OpacityPercent)
		_, _, _ = pSetLayeredWindowAttributes.Call(st.HWND, 0, uintptr(alpha), lwaAlpha)
	}

	insertAfter := hwndNoTopmost
	if st.Pinned {
		insertAfter = hwndTopmost
	}
	_, _, _ = pSetWindowPos.Call(st.HWND, insertAfter, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	if st.Pinned {
		keepTaskbarAboveTopmost()
	}
}

func clampOpacityPercent(p int) int {
	if p < 15 {
		return 15
	}
	if p > 100 {
		return 100
	}
	return p
}

func opacityPercentToByte(p int) uint8 {
	p = clampOpacityPercent(p)
	v := int(float64(p)*255.0/100.0 + 0.5)
	if v < 38 {
		v = 38
	}
	if v > 255 {
		v = 255
	}
	return uint8(v)
}

// FormatStateBadge returns a short status tag like "PIN 65% GHOST".
func FormatStateBadge(st *TrackedState) string {
	var parts []string
	if st.Pinned {
		parts = append(parts, "PIN")
	}
	if st.OpacityPercent < 100 {
		parts = append(parts, fmt.Sprintf("%d%%", st.OpacityPercent))
	}
	if st.Ghost {
		parts = append(parts, "GHOST")
	}
	if len(parts) == 0 {
		return "NORMAL"
	}
	return strings.Join(parts, " · ")
}
