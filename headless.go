//go:build !gui

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	ensureConfig()
	loadConfig()
	loadState()

	go startPoller()

	mux := http.NewServeMux()
	mux.HandleFunc("/", handleStatus)
	mux.HandleFunc("/check", handleCheckNow)
	mux.HandleFunc("/test", handleTest)

	srv := &http.Server{Addr: ":8080", Handler: mux}
	go func() {
		log.Println("HTTP status server listening on :8080")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("HTTP server error: %v", err)
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig

	log.Println("Shutting down…")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
	saveState()
}

func handleStatus(w http.ResponseWriter, r *http.Request) {
	lastCheckMu.Lock()
	t := lastCheck
	lastCheckMu.Unlock()

	stateMu.Lock()
	st := make(map[string]StateEntry)
	for k, v := range state {
		st[k] = v
	}
	stateMu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"status":    "running",
		"lastCheck": t.Format(time.RFC3339),
		"receivers": config.Receivers,
		"state":     st,
	})
}

func handleCheckNow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	go pollAll()
	w.Header().Set("Content-Type", "text/plain")
	fmt.Fprintln(w, "Poll triggered")
}

func handleTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	go sendTest()
	w.Header().Set("Content-Type", "text/plain")
	fmt.Fprintln(w, "Test notification sent")
}
