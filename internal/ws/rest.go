package ws

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/overlay/backend/pkg/models"
)

// ServeAsk handles POST /ask and streams the AI response as Server-Sent Events.
// Supports speaker field: {"question":"...", "speaker":"Interviewer"}
func (h *Handler) ServeAsk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req models.QuestionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Question == "" {
		http.Error(w, `{"error":"invalid payload; expected {\"question\":\"...\"}}`,
			http.StatusBadRequest)
		return
	}

	speaker := req.Speaker
	if speaker == "" {
		speaker = "Interviewer"
	}

	log.Printf("[http] POST /ask [%s]: %q", speaker, req.Question)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()

	ch, err := h.aiClient.StreamTokens(ctx, req.Question, speaker)
	if err != nil {
		writeSSEEvent(w, flusher, "error", err.Error())
		return
	}

	for msg := range ch {
		switch msg.Type {
		case "token":
			writeSSEEvent(w, flusher, "token", msg.Content)
		case "done":
			writeSSEEvent(w, flusher, "done", "")
			return
		case "error":
			writeSSEEvent(w, flusher, "error", msg.Error)
			return
		}
	}
}

// ServeHistory handles GET /api/history — returns full conversation history.
func (h *Handler) ServeHistory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	history := h.aiClient.History.All()
	json.NewEncoder(w).Encode(map[string]interface{}{
		"turns": history,
		"count": len(history),
	})
}

// ServeClearHistory handles POST /api/clear-history.
func (h *Handler) ServeClearHistory(w http.ResponseWriter, r *http.Request) {
	h.aiClient.History.Clear()
	log.Printf("[http] history cleared via API")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func writeSSEEvent(w http.ResponseWriter, f http.Flusher, event, data string) {
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data)
	f.Flush()
}

// ServeConfig exposes non-secret config to the renderer.
func (h *Handler) ServeConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	json.NewEncoder(w).Encode(map[string]string{
		"togetherKey": h.cfg.TogetherAPIKey,
		"model":       h.cfg.Model,
	})
}

// ServeHealth is a simple liveness probe.
func (h *Handler) ServeHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	histCount := len(h.aiClient.History.All())
	fmt.Fprintf(w, `{"status":"ok","model":"%s","history_turns":%d}`, h.cfg.Model, histCount)
}

// ServeCORS handles pre-flight OPTIONS requests.
func ServeCORS(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next(w, r)
	}
}
