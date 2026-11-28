package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
)

func PollAll() {
	updateStatus(fmt.Sprintf("Last check: %s", time.Now().Format("15:04:05")))
	for _, rx := range config.Receivers {
		go PollOne(rx)
	}
}

func PollOne(rx Receiver) {
	addr := net.JoinHostPort(rx.Host, "2202")
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		log.Printf("%s: dial error: %v", rx.Name, err)
		return
	}
	defer conn.Close()

	// Send exactly the Shure Command String from your Node-RED flow
	cmd := fmt.Sprintf("< GET %d BATT_BARS >< GET %d BATT_RUN_TIME >", rx.Ch, rx.Ch)
	_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.WriteString(conn, cmd); err != nil {
		log.Printf("%s: write error: %v", rx.Name, err)
		return
	}

	// Read until deadline (mirrors Node-RED tcp-request timeout behaviour)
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
				break // expected read timeout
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
	Evaluate(rx, text)
}

func Evaluate(rx Receiver, text string) {
	var bars, mins *int

	for _, m := range repRe.FindAllStringSubmatch(text, -1) {
		if len(m) < 4 {
			continue
		}
		v := Atoi(m[3])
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
		return // mic off / no data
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
		// reset after battery swap
		stateMu.Lock()
		state[key] = StateEntry{Level: "ok"}
		stateMu.Unlock()
		SaveState()
	} else if rank[level] > rank[prev.Level] || now.Sub(prev.NotifiedAt) > time.Duration(th.RemindSec)*time.Second {
		send = true
		stateMu.Lock()
		state[key] = StateEntry{Level: level, NotifiedAt: now}
		stateMu.Unlock()
		SaveState()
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

	SendNotification(fmt.Sprintf("%s: %s", rx.Name, detail), title, priority, tags)
}

func SendNotification(body, title, priority, tags string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, "POST", config.NtfyURL, strings.NewReader(body))
	if err != nil {
		log.Printf("ntfy req: %v", err)
		return
	}
	req.Header.Set("Title", title)
	req.Header.Set("Priority", priority)
	req.Header.Set("Tags", tags)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("ntfy post: %v", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		log.Printf("ntfy status %d for: %s", resp.StatusCode, body)
	} else {
		log.Printf("ntfy sent: %s", body)
	}
}

func SendTest() {
	SendNotification("Test alert from QLX-D monitor", "QLX-D alert test", "3", "microphone")
}

func Atoi(s string) int {
	var v int
	fmt.Sscanf(s, "%d", &v)
	return v
}
