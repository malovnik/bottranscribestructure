package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)

	cfg, err := LoadConfig()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	tg := NewTelegram(cfg.TelegramToken)
	dg := NewDeepgram(cfg.DeepgramKey)
	gm := NewGemini(cfg.GeminiKey, cfg.GeminiModel)
	handler := NewHandler(cfg, tg, dg, gm)

	rootCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	go runHealthServer(rootCtx)

	log.Printf("bot started, model=%s", cfg.GeminiModel)
	runPolling(rootCtx, tg, handler)
	log.Printf("bot stopped")
}

// runPolling drives the Telegram long-polling loop. Each update is handled
// in its own goroutine so a slow Deepgram/Gemini call cannot block the loop.
func runPolling(ctx context.Context, tg *Telegram, handler *Handler) {
	var offset int64
	backoff := time.Second
	const maxBackoff = 30 * time.Second

	for {
		if ctx.Err() != nil {
			return
		}

		pollCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		updates, err := tg.GetUpdates(pollCtx, offset, 30)
		cancel()

		if err != nil {
			if errors.Is(err, context.Canceled) {
				return
			}
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				continue
			}
			log.Printf("getUpdates failed: %v (retry in %s)", err, backoff)
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			backoff *= 2
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
			continue
		}
		backoff = time.Second

		for _, u := range updates {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			if u.ChannelPost == nil {
				continue
			}
			post := u.ChannelPost
			go func() {
				defer func() {
					if r := recover(); r != nil {
						log.Printf("panic in handler: %v", r)
					}
				}()
				handler.HandleChannelPost(ctx, post)
			}()
		}
	}
}

// runHealthServer exposes a minimal /health endpoint on $PORT so Railway
// can detect the service as healthy. If $PORT is unset the server is skipped.
func runHealthServer(ctx context.Context) {
	port := os.Getenv("PORT")
	if port == "" {
		return
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("bottranscribestructure"))
	})
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("health server: %v", err)
	}
}
