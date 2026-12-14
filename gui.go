//go:build gui

package main

import (
	_ "embed"
	"log"
	"os"
	"path/filepath"

	"fyne.io/systray"
)

// This embeds icon.ico from the SOURCE folder at compile time.
//
//go:embed icon.ico
var defaultIcon []byte

func main() {
	// Log to file because a GUI-subsystem binary has no console
	logPath := filepath.Join(exeDir, "qlxd.log")
	if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0666); err == nil {
		log.SetOutput(f)
		defer f.Close()
	}

	ensureConfig()
	loadConfig()
	loadState()

	systray.Run(onReady, onExit)
}

func onReady() {
	// Use embedded icon by default.
	// If an icon.ico happens to exist next to the .exe, use that instead.
	iconData := defaultIcon
	if ext, err := os.ReadFile(filepath.Join(exeDir, "icon.ico")); err == nil {
		iconData = ext
	}

	systray.SetIcon(iconData)
	systray.SetTooltip("QLX-D Battery Monitor")

	mStatus := systray.AddMenuItem("Status: idle", "Current status")
	mStatus.Disable()
	systray.AddSeparator()

	mCheckNow := systray.AddMenuItem("Check Now", "Poll receivers immediately")
	mTest := systray.AddMenuItem("Send Test Notification", "Fire a test ntfy message")
	systray.AddSeparator()

	mQuit := systray.AddMenuItem("Quit", "Exit the monitor")

	StatusCallback = func(s string) {
		systray.SetTooltip(s)
		mStatus.SetTitle(s)
	}

	go startPoller()

	go func() {
		for {
			select {
			case <-mCheckNow.ClickedCh:
				go pollAll()
			case <-mTest.ClickedCh:
				go sendTest()
			case <-mQuit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}

func onExit() {
	saveState()
}
