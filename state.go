package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
)

func EnsureConfig() {
	p := filepath.Join(exeDir, "config.json")
	if _, err := os.Stat(p); err == nil {
		return
	}
	// Create a template config so the user can edit it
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
	log.Println("Created default config.json. Please edit receivers/ntfyURL and restart if needed.")
}

func LoadConfig() {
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

func LoadState() {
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

func SaveState() {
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
