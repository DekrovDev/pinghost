package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOrCreateAndSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	cfg, err := LoadOrCreate(path)
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	if cfg.HotkeyPin != "Ctrl+Alt+T" || cfg.HotkeyGhost != "Ctrl+Alt+G" {
		t.Fatalf("unexpected default hotkeys: %+v", cfg)
	}
	if cfg.GhostOpacity != 65 || cfg.OpacityStep != 10 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	cfg.GhostOpacity = 50
	cfg.HotkeyPin = "Ctrl+Shift+P"
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, err := LoadOrCreate(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if loaded.GhostOpacity != 50 || loaded.HotkeyPin != "Ctrl+Shift+P" {
		t.Fatalf("mismatch after reload: %+v", loaded)
	}
}

func TestZeroedConfigRecovery(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, make([]byte, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadOrCreate(path)
	if err != nil {
		t.Fatalf("recovery failed: %v", err)
	}
	if cfg.HotkeyPin != "Ctrl+Alt+T" {
		t.Fatalf("expected default after recovery, got %+v", cfg)
	}
}

func TestParseAndFormatHotkey(t *testing.T) {
	cases := []struct {
		in   string
		mods uint32
		vk   uint32
		out  string
	}{
		{"Ctrl+Alt+T", ModControl | ModAlt, 'T', "Ctrl+Alt+T"},
		{"ctrl+alt+up", ModControl | ModAlt, 0x26, "Ctrl+Alt+Up"},
		{"Shift+F9", ModShift, 0x78, "Shift+F9"},
		{"none", 0, 0, "none"},
	}
	for _, tc := range cases {
		mods, vk, err := ParseHotkey(tc.in)
		if err != nil {
			t.Fatalf("ParseHotkey(%q): %v", tc.in, err)
		}
		if mods != tc.mods || vk != tc.vk {
			t.Fatalf("ParseHotkey(%q) = (%d,%d), want (%d,%d)", tc.in, mods, vk, tc.mods, tc.vk)
		}
		if got := FormatHotkey(mods, vk); got != tc.out {
			t.Fatalf("FormatHotkey = %q, want %q", got, tc.out)
		}
	}
	if _, _, err := ParseHotkey("Ctrl+Alt"); err == nil {
		t.Fatal("expected error for missing key token")
	}
}
