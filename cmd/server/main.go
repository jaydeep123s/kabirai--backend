package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/overlay/backend/internal/ai"
	"github.com/overlay/backend/internal/config"
	"github.com/overlay/backend/internal/rag"
	wshandler "github.com/overlay/backend/internal/ws"
)

func main() {
	log.SetFlags(log.Ltime | log.Lshortfile)
	log.Println("░░  Overlay Backend v4 — RAG Edition  ░░")

	// ── Config ────────────────────────────────────────────────────────────────
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}
	log.Printf("model  : %s", cfg.Model)
	log.Printf("port   : %s", cfg.ServerPort)

	// ── RAG store ─────────────────────────────────────────────────────────────
	// Seeded with the static system prompt from config; BuildSystemPrompt()
	// appends resume + JD context blocks dynamically when they are uploaded.
	ragStore := rag.New(cfg.SystemPrompt)

	// ── Wire dependencies ─────────────────────────────────────────────────────
	aiClient := ai.New(cfg)

	// Hook the RAG store into the AI client so every StreamTokens call uses
	// the latest enriched prompt — no restart needed after upload.
	aiClient.PromptFn = ragStore.BuildSystemPrompt

	wsHandler := wshandler.New(aiClient, cfg)
	ragHandler := wshandler.NewRAGHandler(ragStore)

	// ── Routes ────────────────────────────────────────────────────────────────
	mux := http.NewServeMux()

	// Original endpoints — unchanged
	mux.HandleFunc("/health", wsHandler.ServeHealth)
	mux.HandleFunc("/ask",    wshandler.ServeCORS(wsHandler.ServeAsk))
	mux.HandleFunc("/ws",     wsHandler.ServeWS)

	// New RAG endpoints
	mux.HandleFunc("/api/upload-resume",   wshandler.ServeCORS(ragHandler.ServeUploadResume))
	mux.HandleFunc("/api/upload-jd",       wshandler.ServeCORS(ragHandler.ServeUploadJD))
	mux.HandleFunc("/api/context-status",  wshandler.ServeCORS(ragHandler.ServeContextStatus))
	mux.HandleFunc("/api/config",          wshandler.ServeCORS(wsHandler.ServeConfig))

	// Conversation history endpoints
	mux.HandleFunc("/api/history",         wshandler.ServeCORS(wsHandler.ServeHistory))
	mux.HandleFunc("/api/clear-history",   wshandler.ServeCORS(wsHandler.ServeClearHistory))

	// ── Server ────────────────────────────────────────────────────────────────
	srv := &http.Server{
		Addr:         ":" + cfg.ServerPort,
		Handler:      loggingMiddleware(mux),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 120 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("listening on http://localhost:%s", cfg.ServerPort)
		log.Printf("  WebSocket        : ws://localhost:%s/ws", cfg.ServerPort)
		log.Printf("  REST/SSE         : POST http://localhost:%s/ask", cfg.ServerPort)
		log.Printf("  Health           : GET  http://localhost:%s/health", cfg.ServerPort)
		log.Printf("  Upload Resume    : POST http://localhost:%s/api/upload-resume", cfg.ServerPort)
		log.Printf("  Upload JD        : POST http://localhost:%s/api/upload-jd", cfg.ServerPort)
		log.Printf("  Context Status   : GET  http://localhost:%s/api/context-status", cfg.ServerPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-quit
	log.Println("shutting down...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("forced shutdown: %v", err)
	}
	log.Println("stopped.")
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s  %v", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}
