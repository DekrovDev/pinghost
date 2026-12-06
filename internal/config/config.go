package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const headerComment = `# PinGhost config.
# Hotkey examples: "Ctrl+Alt+T", "Ctrl+Shift+G", "Alt+Up", "F9", or "none" to disable.
# ghost_opacity: default opacity (15..100) applied when enabling Ghost mode if window is 100%.
# opacity_step: step (5..50) for opacity up/down hotkeys and capsule buttons.
`

// Win32 RegisterHotKey modifier flags.
const (
	ModAlt     uint32 = 0x0001
	ModControl uint32 = 0x0002
	ModShift   uint32 = 0x0004
	ModWin     uint32 = 0x0008
)

// Config stores persistent user settings for PinGhost.
type Config struct {
	HotkeyPin         string `json:"hotkey_pin"`
	HotkeyGhost       string `json:"hotkey_ghost"`
	HotkeyOpacityUp   string `json:"hotkey_opacity_up"`
	HotkeyOpacityDown string `json:"hotkey_opacity_down"`
	HotkeyRestoreAll  string `json:"hotkey_restore_all"`
	GhostOpacity      int    `json:"ghost_opacity"`
	OpacityStep       int    `json:"opacity_step"`
	ShowBorder        bool   `json:"show_border"`
	ShowCapsule       bool   `json:"show_capsule"`
}

// DefaultConfig returns sensible out-of-the-box settings.
func DefaultConfig() Config {
	return Config{
		HotkeyPin:         "Ctrl+Alt+T",
		HotkeyGhost:       "Ctrl+Alt+G",
		HotkeyOpacityUp:   "Ctrl+Alt+Up",
		HotkeyOpacityDown: "Ctrl+Alt+Down",
		HotkeyRestoreAll:  "Ctrl+Alt+R",
		GhostOpacity:      65,
		OpacityStep:       10,
		ShowBorder:        true,
		ShowCapsule:       true,
	}
}

// DefaultPath resolves config.json next to executable if present, otherwise %APPDATA%\pinghost\config.json.
func DefaultPath() string {
	if exe, err := os.Executable(); err == nil {
		local := filepath.Join(filepath.Dir(exe), "config.json")
		if _, err := os.Stat(local); err == nil {
			return local
		}
	}
	cfgDir, err := os.UserConfigDir()
	if err != nil || cfgDir == "" {
		return "config.json"
	}
	return filepath.Join(cfgDir, "pinghost", "config.json")
}

// LoadOrCreate reads config from path, creating or recovering it cleanly if missing or zeroed.
func LoadOrCreate(path string) (Config, error) {
	cfg := DefaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			_ = Save(path, cfg)
			return cfg, nil
		}
		return cfg, err
	}
	if len(data) == 0 || isAllZeroBytes(data) {
		_ = Save(path, cfg)
		return cfg, nil
	}
	if err := json.Unmarshal(stripComments(data), &cfg); err != nil {
		return cfg, err
	}
	cfg = normalize(cfg)
	return cfg, nil
}

// Save writes config atomically with a helpful header comment.
func Save(path string, cfg Config) error {
	cfg = normalize(cfg)
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0o755)
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	payload := append([]byte(headerComment), raw...)
	payload = append(payload, '\n')

	tmp, err := os.CreateTemp(dir, "config-*.tmp")
	if err != nil {
		return os.WriteFile(path, payload, 0o600)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	_ = tmp.Sync()
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return os.WriteFile(path, payload, 0o600)
	}
	return nil
}

func normalize(cfg Config) Config {
	def := DefaultConfig()
	if strings.TrimSpace(cfg.HotkeyPin) == "" {
		cfg.HotkeyPin = def.HotkeyPin
	}
	if strings.TrimSpace(cfg.HotkeyGhost) == "" {
		cfg.HotkeyGhost = def.HotkeyGhost
	}
	if strings.TrimSpace(cfg.HotkeyOpacityUp) == "" {
		cfg.HotkeyOpacityUp = def.HotkeyOpacityUp
	}
	if strings.TrimSpace(cfg.HotkeyOpacityDown) == "" {
		cfg.HotkeyOpacityDown = def.HotkeyOpacityDown
	}
	if strings.TrimSpace(cfg.HotkeyRestoreAll) == "" {
		cfg.HotkeyRestoreAll = def.HotkeyRestoreAll
	}
	if cfg.GhostOpacity < 15 {
		cfg.GhostOpacity = def.GhostOpacity
	} else if cfg.GhostOpacity > 100 {
		cfg.GhostOpacity = 100
	}
	if cfg.OpacityStep < 5 {
		cfg.OpacityStep = def.OpacityStep
	} else if cfg.OpacityStep > 50 {
		cfg.OpacityStep = 50
	}
	return cfg
}

// ParseHotkey parses strings like "Ctrl+Alt+T" or "none".
func ParseHotkey(s string) (mods uint32, vk uint32, err error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || strings.EqualFold(trimmed, "none") || strings.EqualFold(trimmed, "off") {
		return 0, 0, nil
	}
	parts := strings.Split(trimmed, "+")
	var keyPart string
	for _, raw := range parts {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		switch strings.ToLower(tok) {
		case "ctrl", "control":
			mods |= ModControl
		case "alt":
			mods |= ModAlt
		case "shift":
			mods |= ModShift
		case "win", "super":
			mods |= ModWin
		default:
			if keyPart != "" {
				return 0, 0, fmt.Errorf("multiple key tokens in hotkey %q", s)
			}
			keyPart = tok
		}
	}
	if keyPart == "" {
		return 0, 0, errors.New("missing key token in hotkey")
	}
	vk, ok := parseVirtualKey(keyPart)
	if !ok {
		return 0, 0, fmt.Errorf("unsupported key %q in hotkey %q", keyPart, s)
	}
	return mods, vk, nil
}

// FormatHotkey formats Win32 modifiers + VK into a human-readable string.
func FormatHotkey(mods uint32, vk uint32) string {
	if vk == 0 {
		return "none"
	}
	var parts []string
	if mods&ModControl != 0 {
		parts = append(parts, "Ctrl")
	}
	if mods&ModAlt != 0 {
		parts = append(parts, "Alt")
	}
	if mods&ModShift != 0 {
		parts = append(parts, "Shift")
	}
	if mods&ModWin != 0 {
		parts = append(parts, "Win")
	}
	parts = append(parts, FormatVirtualKey(vk))
	return strings.Join(parts, "+")
}

// FormatVirtualKey converts a Win32 virtual key code into a display label.
func FormatVirtualKey(vk uint32) string {
	switch {
	case vk >= 'A' && vk <= 'Z':
		return string(rune(vk))
	case vk >= '0' && vk <= '9':
		return string(rune(vk))
	case vk >= 0x70 && vk <= 0x7B:
		return fmt.Sprintf("F%d", vk-0x70+1)
	case vk == 0x2C:
		return "PrintScreen"
	case vk == 0x20:
		return "Space"
	case vk == 0x09:
		return "Tab"
	case vk == 0x26:
		return "Up"
	case vk == 0x28:
		return "Down"
	case vk == 0x25:
		return "Left"
	case vk == 0x27:
		return "Right"
	case vk == 0xBB:
		return "Plus"
	case vk == 0xBD:
		return "Minus"
	default:
		return fmt.Sprintf("0x%02X", vk)
	}
}

func parseVirtualKey(tok string) (uint32, bool) {
	u := strings.ToUpper(strings.TrimSpace(tok))
	if len(u) == 1 {
		ch := u[0]
		if (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') {
			return uint32(ch), true
		}
	}
	if strings.HasPrefix(u, "F") && len(u) >= 2 && len(u) <= 3 {
		if n, err := strconv.Atoi(u[1:]); err == nil && n >= 1 && n <= 12 {
			return uint32(0x70 + n - 1), true
		}
	}
	switch u {
	case "PRINTSCREEN", "PRTSC", "PRINT":
		return 0x2C, true
	case "SPACE":
		return 0x20, true
	case "TAB":
		return 0x09, true
	case "UP":
		return 0x26, true
	case "DOWN":
		return 0x28, true
	case "LEFT":
		return 0x25, true
	case "RIGHT":
		return 0x27, true
	case "PLUS", "EQUAL", "=":
		return 0xBB, true
	case "MINUS", "-":
		return 0xBD, true
	}
	return 0, false
}

func isAllZeroBytes(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}

func stripComments(data []byte) []byte {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	lines := bytes.Split(data, []byte("\n"))
	out := make([][]byte, 0, len(lines))
	for _, line := range lines {
		trimmed := bytes.TrimSpace(line)
		if bytes.HasPrefix(trimmed, []byte("#")) || bytes.HasPrefix(trimmed, []byte("//")) {
			continue
		}
		out = append(out, line)
	}
	return bytes.Join(out, []byte("\n"))
}
