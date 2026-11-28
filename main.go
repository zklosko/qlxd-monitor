package main

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"fyne.io/systray"
)

// ---------- Types ----------

type Receiver struct {
	Name string `json:"name"`
	Host string `json:"host"`
	Ch   int    `json:"ch"`
}

type Thresholds struct {
	LowMin    int `json:"lowMin"`
	CritMin   int `json:"critMin"`
	LowBars   int `json:"lowBars"`
	CritBars  int `json:"critBars"`
	RemindSec int `json:"remindSec"`
}

type Config struct {
	Receivers  []Receiver `json:"receivers"`
	NtfyURL    string     `json:"ntfyURL"`
	Thresholds Thresholds `json:"thresholds"`
}

type StateEntry struct {
	Level      string    `json:"level"`
	NotifiedAt time.Time `json:"notifiedAt"`
}

// ---------- Globals ----------

var (
	config  Config
	state   map[string]StateEntry
	stateMu sync.Mutex
	exeDir  string

	repRe = regexp.MustCompile(`REP\s+(\d)\s+(BATT_BARS|BATT_RUN_TIME)\s+(\d+)`)

	mStatus *systray.MenuItem
)

func init() {
	ex, err := os.Executable()
	if err != nil {
		exeDir = "."
	} else {
		exeDir = filepath.Dir(ex)
	}
}

// ---------- Entry ----------

func main() {
	// Log to file because a GUI-subprocess has no console
	logPath := filepath.Join(exeDir, "qlxd.log")
	if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0666); err == nil {
		log.SetOutput(f)
	} else {
		log.SetOutput(io.Discard)
	}

	EnsureConfig()
	LoadConfig()
	LoadState()

	systray.Run(onReady, onExit)
}

// ---------- Systray lifecycle ----------

func onReady() {
	// Icon
	if data, err := os.ReadFile(filepath.Join(exeDir, "icon.ico")); err == nil {
		systray.SetIcon(data)
	} else {
		log.Println("No icon.ico found; tray icon may be blank. Use the PowerShell snippet in README to create one.")
	}
	systray.SetTooltip("QLX-D Battery Monitor")

	mStatus = systray.AddMenuItem("Status: idle", "Status line")
	mStatus.Disable()
	systray.AddSeparator()

	mCheckNow := systray.AddMenuItem("Check Now", "Poll receivers immediately")
	mTest := systray.AddMenuItem("Send Test Notification", "Fire a test ntfy message")
	systray.AddSeparator()

	mQuit := systray.AddMenuItem("Quit", "Exit the monitor")

	// Background polling: initial 5 s delay like the Node-RED inject node
	go func() {
		time.Sleep(5 * time.Second)
		PollAll()

		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			PollAll()
		}
	}()

	// Menu click handlers
	go func() {
		for {
			select {
			case <-mCheckNow.ClickedCh:
				go PollAll()
			case <-mTest.ClickedCh:
				go SendTest()
			case <-mQuit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}

func onExit() {
	SaveState()
}

func updateStatus(text string) {
	mStatus.SetTitle(text)
}
