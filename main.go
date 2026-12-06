package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/DekrovDev/pinghost/internal/config"
	"github.com/DekrovDev/pinghost/internal/win"
)

const version = "0.1.0"

func main() {
	versionFlag := flag.Bool("version", false, "Print PinGhost version and exit")
	configFlag := flag.String("config", "", "Custom config.json path")
	listFlag := flag.Bool("list", false, "CLI mode: list visible top-level windows and their states")
	pinFlag := flag.String("pin", "", "CLI mode: pin window Always-on-Top by title/process/HWND")
	unpinFlag := flag.String("unpin", "", "CLI mode: unpin window by title/process/HWND")
	targetFlag := flag.String("target", "", "CLI mode: target window for --opacity or --ghost")
	opacityFlag := flag.Int("opacity", -1, "CLI mode: set window opacity (15..100) for --target")
	ghostFlag := flag.String("ghost", "", "CLI mode: set click-through (on|off) for --target")
	restoreAllFlag := flag.Bool("restore-all", false, "CLI mode: clear Always-on-Top, transparency, and click-through on all visible windows")
	flag.Parse()

	if *versionFlag {
		fmt.Printf("PinGhost %s\n", version)
		return
	}

	cfgPath := *configFlag
	if cfgPath == "" {
		cfgPath = config.DefaultPath()
	}
	cfg, err := config.LoadOrCreate(cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "PinGhost config error (%s): %v\n", cfgPath, err)
		os.Exit(1)
	}

	if *listFlag || *pinFlag != "" || *unpinFlag != "" || *opacityFlag >= 0 || *ghostFlag != "" || *restoreAllFlag {
		if err := runCLI(cfg, *listFlag, *pinFlag, *unpinFlag, *targetFlag, *opacityFlag, *ghostFlag, *restoreAllFlag); err != nil {
			fmt.Fprintf(os.Stderr, "PinGhost CLI error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if err := win.RunApp(cfg, cfgPath); err != nil {
		fmt.Fprintf(os.Stderr, "PinGhost startup error: %v\n", err)
		os.Exit(1)
	}
}

func runCLI(cfg config.Config, list bool, pinQ, unpinQ, targetQ string, opacity int, ghost string, restoreAll bool) error {
	win.EnablePerMonitorDPI()
	sm := win.NewStateManager()

	if list {
		wins := sm.ListVisibleWindows()
		for _, w := range wins {
			pct := int(float64(w.Alpha)*100.0/255.0 + 0.5)
			fmt.Printf("0x%08X  topmost=%-5v  ghost=%-5v  alpha=%3d%%  [%s] %s\n",
				w.HWND, w.Topmost, w.ClickThrough, pct, w.Process, w.Title)
		}
		return nil
	}

	if restoreAll {
		for _, w := range sm.ListVisibleWindows() {
			if w.Topmost || w.ClickThrough || w.Alpha < 255 {
				_, _ = sm.SetGhost(w.HWND, false, 100)
				_, _ = sm.SetPin(w.HWND, false)
				_, _ = sm.SetOpacity(w.HWND, 100)
			}
		}
		fmt.Println("Restored all visible windows.")
		return nil
	}

	if pinQ != "" {
		w, err := sm.FindWindowByQuery(pinQ)
		if err != nil {
			return err
		}
		st, err := sm.SetPin(w.HWND, true)
		if err != nil {
			return err
		}
		fmt.Printf("Pinned 0x%08X [%s] (%s)\n", st.HWND, st.Title, win.FormatStateBadge(st))
		return nil
	}

	if unpinQ != "" {
		w, err := sm.FindWindowByQuery(unpinQ)
		if err != nil {
			return err
		}
		st, err := sm.SetPin(w.HWND, false)
		if err != nil {
			return err
		}
		fmt.Printf("Unpinned 0x%08X [%s] (%s)\n", st.HWND, st.Title, win.FormatStateBadge(st))
		return nil
	}

	if targetQ == "" {
		return fmt.Errorf("--target is required with --opacity or --ghost")
	}
	w, err := sm.FindWindowByQuery(targetQ)
	if err != nil {
		return err
	}

	if opacity >= 0 {
		st, err := sm.SetOpacity(w.HWND, opacity)
		if err != nil {
			return err
		}
		fmt.Printf("Opacity 0x%08X [%s] -> %d%%\n", st.HWND, st.Title, st.OpacityPercent)
	}
	if ghost != "" {
		on := strings.EqualFold(ghost, "on") || strings.EqualFold(ghost, "true") || ghost == "1"
		st, err := sm.SetGhost(w.HWND, on, cfg.GhostOpacity)
		if err != nil {
			return err
		}
		fmt.Printf("Ghost 0x%08X [%s] -> %s\n", st.HWND, st.Title, win.FormatStateBadge(st))
	}
	return nil
}
