package ws

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/overlay/backend/internal/ai"
	"github.com/overlay/backend/internal/config"
	"github.com/overlay/backend/pkg/models"
)

var upgrader = websocket.Upgrader{
	HandshakeTimeout: 10 * time.Second,
	ReadBufferSize:   1024,
	WriteBufferSize:  4096,
	CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		return origin == "" ||
			origin == "file://" ||
			origin == "http://localhost" ||
			origin == "null"
	},
}

// Handler manages WebSocket connections and streams AI responses.
type Handler struct {
	aiClient *ai.Client
	cfg      *config.Config
}

// New creates a Handler wired to the given AI client.
func New(aiClient *ai.Client, cfg *config.Config) *Handler {
	return &Handler{aiClient: aiClient, cfg: cfg}
}

// ServeWS upgrades the HTTP connection to WebSocket and enters the read loop.
// Inbound message format:
//
//	{question:"...", speaker:"Interviewer"|"Candidate"}   — ask question
//	{type:"clear_history"}                                — reset session
//	{type:"get_history"}                                  — get all turns
func (h *Handler) ServeWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[ws] upgrade error: %v", err)
		return
	}
	defer conn.Close()

	log.Printf("[ws] client connected: %s", r.RemoteAddr)

	var writeMu sync.Mutex
	send := func(msg models.WSMessage) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return conn.WriteJSON(msg)
	}

	var (
		streamCancel context.CancelFunc
		streamMu     sync.Mutex
	)
	cancelActive := func() {
		streamMu.Lock()
		defer streamMu.Unlock()
		if streamCancel != nil {
			streamCancel()
			streamCancel = nil
		}
	}
	defer cancelActive()

	conn.SetReadDeadline(time.Now().Add(10 * time.Minute))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(10 * time.Minute))
		return nil
	})

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	go func() {
		for range ticker.C {
			writeMu.Lock()
			_ = conn.WriteMessage(websocket.PingMessage, nil)
			writeMu.Unlock()
		}
	}()

	for {
		_, rawMsg, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err,
				websocket.CloseGoingAway,
				websocket.CloseNormalClosure,
			) {
				log.Printf("[ws] unexpected close: %v", err)
			}
			break
		}
		conn.SetReadDeadline(time.Now().Add(10 * time.Minute))

		// Parse generic to handle multiple types
		var raw map[string]interface{}
		if err := json.Unmarshal(rawMsg, &raw); err != nil {
			_ = send(models.WSMessage{Type: "error", Error: "invalid JSON"})
			continue
		}

		msgType, _ := raw["type"].(string)

		switch msgType {
		case "clear_history":
			h.aiClient.History.Clear()
			log.Printf("[ws] history cleared")
			_ = send(models.WSMessage{Type: "done", Content: "history_cleared"})
			continue
		case "get_history":
			history := h.aiClient.History.All()
			_ = send(models.WSMessage{Type: "history", History: history})
			continue
		}

		// Default: question
		var req models.QuestionRequest
		if err := json.Unmarshal(rawMsg, &req); err != nil || req.Question == "" {
			_ = send(models.WSMessage{
				Type:  "error",
				Error: `invalid payload; expected {"question":"..."}`,
			})
			continue
		}

		speaker := req.Speaker
		if speaker == "" {
			speaker = "Interviewer"
		}

		log.Printf("[ws] [%s]: %q", speaker, req.Question)

		cancelActive()

		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		streamMu.Lock()
		streamCancel = cancel
		streamMu.Unlock()

		go func(ctx context.Context, question, speaker string) {
			defer cancel()
			ch, err := h.aiClient.StreamTokens(ctx, question, speaker)
			if err != nil {
				log.Printf("[ws] stream error: %v", err)
				_ = send(models.WSMessage{Type: "error", Error: err.Error()})
				return
			}
			for msg := range ch {
				if err := send(msg); err != nil {
					log.Printf("[ws] send error: %v", err)
					return
				}
			}
		}(ctx, req.Question, speaker)
	}

	log.Printf("[ws] client disconnected: %s", r.RemoteAddr)
}
