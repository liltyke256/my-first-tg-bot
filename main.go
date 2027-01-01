package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

func envStr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}

func main() {
	botToken := os.Getenv("BOT_TOKEN")
	workerURL := os.Getenv("WORKER_URL")
	workerToken := os.Getenv("WORKER_API_TOKEN")
	dataDir := envStr("DATA_DIR", "./data")
	port := envStr("PORT", "8080")
	maxTGFileMB := envInt("MAX_TG_FILE_MB", 20)

	if botToken == "" || workerURL == "" {
		log.Fatal("BOT_TOKEN and WORKER_URL are required")
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		log.Fatalf("mkdir data dir: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	tg := NewTelegramClient(botToken)
	worker := NewWorkerClient(workerURL, workerToken)
	bot := NewBot(ctx, tg, worker, dataDir, maxTGFileMB)

	// Lightweight HTTP health endpoint for Render/Fly web-service hosting.
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true}`)
	})
	hs := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("health server error: %v", err)
		}
	}()
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = hs.Shutdown(shutCtx)
	}()

	log.Printf("videotool tg bot started (worker=%s, max_tg_file=%dMB, health=:%s/health)",
		workerURL, maxTGFileMB, port)

	var offset int64
	for {
		if ctx.Err() != nil {
			log.Println("shutting down")
			return
		}
		updates, err := tg.GetUpdates(ctx, offset, 30)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("getUpdates error: %v", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
			continue
		}
		for _, u := range updates {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			go bot.HandleUpdate(u)
		}
	}
}
