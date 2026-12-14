package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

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

var (
	config  Config
	state   map[string]StateEntry
	stateMu sync.Mutex
	exeDir  string

	repRe = regexp.MustCompile(`REP\s+(\d)\s+(BATT_BARS|BATT_RUN_TIME)\s+(\d+)`)

	lastCheck   time.Time
	lastCheckMu sync.Mutex

	// StatusCallback is set by the GUI build to update the tray tooltip.
	StatusCallback func(string)
)

func init() {
	if ex, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(ex)
	} else {
		exeDir = "."
	}
}

func ensureConfig() {
	p := filepath.Join(exeDir, "config.json")
	if _, err := os.Stat(p); err == nil {
		return
	}
	cfg := Config{
		Receivers: []Receiver{
			{Name: "Host Handheld", Host: "192.168.1.51", Ch: 1},
			{Name: "Panel Lav 1", Host: "192.168.1.52", Ch: 1},
			{Name: "Panel Lav 2", Host: "192.168.1.53", Ch: 1},
		},
		NtfyURL: "https://ntfy.sh/CHANGE-ME-to-something-unguessable",
		Thresholds: Thresholds{
			LowMin: 60, CritMin: 20, LowBars: 1, CritBars: 0, RemindSec: 900,
		},
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	_ = os.WriteFile(p, b, 0666)
	log.Println("Created default config.json. Please edit and restart if needed.")
}

func loadConfig() {
	p := filepath.Join(exeDir, "config.json")
	b, err := os.ReadFile(p)
	if err != nil {
		log.Fatalf("read config.json: %v", err)
	}
	if err := json.Unmarshal(b, &config); err != nil {
		log.Fatalf("parse config.json: %v", err)
	}
	if config.NtfyURL == "" {
		config.NtfyURL = "https://ntfy.sh/CHANGE-ME"
	}
}

func loadState() {
	p := filepath.Join(exeDir, "state.json")
	b, err := os.ReadFile(p)
	if err != nil {
		state = make(map[string]StateEntry)
		return
	}
	var s map[string]StateEntry
	if err := json.Unmarshal(b, &s); err != nil {
		state = make(map[string]StateEntry)
		return
	}
	state = s
}

func saveState() {
	stateMu.Lock()
	defer stateMu.Unlock()
	b, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return
	}
	tmp := filepath.Join(exeDir, "state.json.tmp")
	if err := os.WriteFile(tmp, b, 0666); err != nil {
		return
	}
	_ = os.Rename(tmp, filepath.Join(exeDir, "state.json"))
}

func startPoller() {
	time.Sleep(5 * time.Second)
	pollAll()

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		pollAll()
	}
}

func pollAll() {
	lastCheckMu.Lock()
	lastCheck = time.Now()
	t := lastCheck
	lastCheckMu.Unlock()

	txt := fmt.Sprintf("Last check: %s", t.Format("15:04:05"))
	if StatusCallback != nil {
		StatusCallback(txt)
	} else {
		log.Println(txt)
	}

	for _, rx := range config.Receivers {
		go pollOne(rx)
	}
}

func pollOne(rx Receiver) {
	addr := net.JoinHostPort(rx.Host, "2202")
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		log.Printf("%s: dial error: %v", rx.Name, err)
		return
	}
	defer conn.Close()

	cmd := fmt.Sprintf("< GET %d BATT_BARS >< GET %d BATT_RUN_TIME >", rx.Ch, rx.Ch)
	_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.WriteString(conn, cmd); err != nil {
		log.Printf("%s: write error: %v", rx.Name, err)
		return
	}

	_ = conn.SetReadDeadline(time.Now().Add(1 * time.Second))
	var buf bytes.Buffer
	tmp := make([]byte, 512)
	for {
		n, err := conn.Read(tmp)
		if n > 0 {
			buf.Write(tmp[:n])
		}
		if err != nil {
			if opErr, ok := err.(net.Error); ok && opErr.Timeout() {
				break
			}
			if err == io.EOF {
				break
			}
			log.Printf("%s: read error: %v", rx.Name, err)
			break
		}
	}

	text := buf.String()
	if text == "" {
		return
	}
	evaluate(rx, text)
}

func evaluate(rx Receiver, text string) {
	var bars, mins *int
	for _, m := range repRe.FindAllStringSubmatch(text, -1) {
		if len(m) < 4 {
			continue
		}
		v := atoi(m[3])
		switch m[2] {
		case "BATT_BARS":
			if v <= 5 {
				bars = &v
			}
		case "BATT_RUN_TIME":
			if v < 65000 {
				mins = &v
			}
		}
	}
	if bars == nil && mins == nil {
		return
	}

	level := "ok"
	th := config.Thresholds
	if mins != nil {
		if *mins <= th.CritMin {
			level = "crit"
		} else if *mins <= th.LowMin {
			level = "low"
		}
	} else if bars != nil {
		if *bars <= th.CritBars {
			level = "crit"
		} else if *bars <= th.LowBars {
			level = "low"
		}
	}

	key := fmt.Sprintf("%s:%d", rx.Host, rx.Ch)

	stateMu.Lock()
	prev := state[key]
	stateMu.Unlock()

	rank := map[string]int{"ok": 0, "low": 1, "crit": 2}
	now := time.Now()
	send := false

	if level == "ok" {
		stateMu.Lock()
		state[key] = StateEntry{Level: "ok"}
		stateMu.Unlock()
		saveState()
	} else if rank[level] > rank[prev.Level] || now.Sub(prev.NotifiedAt) > time.Duration(th.RemindSec)*time.Second {
		send = true
		stateMu.Lock()
		state[key] = StateEntry{Level: level, NotifiedAt: now}
		stateMu.Unlock()
		saveState()
	}
	if !send {
		return
	}

	var detail string
	if mins != nil {
		detail = fmt.Sprintf("%d min left", *mins)
	} else {
		detail = fmt.Sprintf("%d/5 bars", *bars)
	}

	title := "Mic battery low"
	priority := "4"
	tags := "battery"
	if level == "crit" {
		title = "MIC BATTERY CRITICAL"
		priority = "5"
		tags = "rotating_light,battery"
	}
	sendNotification(fmt.Sprintf("%s: %s", rx.Name, detail), title, priority, tags)
}

func sendNotification(body, title, priority, tags string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, "POST", config.NtfyURL, strings.NewReader(body))
	if err != nil {
		log.Printf("ntfy req error: %v", err)
		return
	}
	req.Header.Set("Title", title)
	req.Header.Set("Priority", priority)
	req.Header.Set("Tags", tags)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("ntfy post error: %v", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		log.Printf("ntfy status %d for: %s", resp.StatusCode, body)
	} else {
		log.Printf("ntfy sent: %s", body)
	}
}

func sendTest() {
	sendNotification("Test alert from QLX-D monitor", "QLX-D alert test", "3", "microphone")
}

func atoi(s string) int {
	var v int
	fmt.Sscanf(s, "%d", &v)
	return v
}
