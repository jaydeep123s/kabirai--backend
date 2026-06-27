package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/overlay/backend/internal/config"
	"github.com/overlay/backend/pkg/models"
)

// ConversationHistory holds the full interview session in memory.
// Thread-safe — multiple goroutines may read/write concurrently.
type ConversationHistory struct {
	mu    sync.RWMutex
	turns []models.ConversationTurn
}

func (h *ConversationHistory) Add(speaker, text, answer string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.turns = append(h.turns, models.ConversationTurn{
		Speaker: speaker,
		Text:    text,
		Answer:  answer,
	})
}

func (h *ConversationHistory) All() []models.ConversationTurn {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]models.ConversationTurn, len(h.turns))
	copy(out, h.turns)
	return out
}

func (h *ConversationHistory) Clear() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.turns = nil
}

// BuildMessages converts conversation history into Together AI message array.
// Keeps last N turns to avoid context overflow (DeepSeek V4 Pro: 128k ctx).
func (h *ConversationHistory) BuildMessages(systemPrompt string) []models.Message {
	h.mu.RLock()
	turns := make([]models.ConversationTurn, len(h.turns))
	copy(turns, h.turns)
	h.mu.RUnlock()

	msgs := []models.Message{
		{Role: "system", Content: systemPrompt},
	}

	// Keep last 20 turns max (10 Q&A pairs) to avoid token overflow
	start := 0
	if len(turns) > 20 {
		start = len(turns) - 20
	}

	for _, t := range turns[start:] {
		// Each turn: user message = what was said, assistant = our answer
		userContent := fmt.Sprintf("[%s]: %s", t.Speaker, t.Text)
		msgs = append(msgs, models.Message{Role: "user", Content: userContent})
		if t.Answer != "" {
			msgs = append(msgs, models.Message{Role: "assistant", Content: t.Answer})
		}
	}

	return msgs
}

// Client wraps the Together AI HTTP API with conversation memory.
type Client struct {
	cfg        *config.Config
	httpClient *http.Client
	History    *ConversationHistory

	// PromptFn is called on each request to get the current system prompt.
	// Allows RAG store to inject resume/JD context dynamically.
	PromptFn func() string
}

// New creates a ready-to-use Together AI client with conversation history.
func New(cfg *config.Config) *Client {
	return &Client{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 120 * time.Second,
		},
		History: &ConversationHistory{},
	}
}

// StreamTokens calls the Together AI streaming endpoint with full conversation
// context. Sends each text token to the returned channel.
// speaker: "Interviewer" | "Candidate" | "" (auto-detect)
func (c *Client) StreamTokens(ctx context.Context, question, speaker string) (<-chan models.WSMessage, error) {
	// Resolve system prompt
	systemPrompt := c.cfg.SystemPrompt
	if c.PromptFn != nil {
		systemPrompt = c.PromptFn()
	}

	// Add this question to history BEFORE building messages
	// (so the model sees it as context)
	if speaker == "" {
		speaker = "Interviewer" // default — treat unknown as interviewer question
	}
	c.History.Add(speaker, question, "") // answer filled in after stream

	// Build full conversation messages
	msgs := c.History.BuildMessages(systemPrompt)

	body := models.TogetherRequest{
		Model:       c.cfg.Model,
		Messages:    msgs,
		Stream:      true,
		MaxTokens:   600,
		Temperature: 0.55,
		TopP:        0.9,
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		c.cfg.TogetherAPIURL,
		bytes.NewReader(payload),
	)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.cfg.TogetherAPIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("together ai request: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("together ai %d: %s", resp.StatusCode, string(b))
	}

	ch := make(chan models.WSMessage, 128) // bigger buffer = less backpressure = faster display

	go func() {
		defer resp.Body.Close()
		defer close(ch)

		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 64*1024), 64*1024)

		var fullAnswer strings.Builder

		for scanner.Scan() {
			select {
			case <-ctx.Done():
				return
			default:
			}

			line := scanner.Text()

			if !strings.HasPrefix(line, "data: ") {
				continue
			}

			data := strings.TrimPrefix(line, "data: ")

			if data == "[DONE]" {
				// Save full answer to history
				answer := fullAnswer.String()
				c.History.UpdateLastAnswer(answer)
				ch <- models.WSMessage{Type: "done"}
				return
			}

			var chunk models.StreamChunk
			if err := json.Unmarshal([]byte(data), &chunk); err != nil {
				continue
			}

			for _, choice := range chunk.Choices {
				if token := choice.Delta.Content; token != "" {
					fullAnswer.WriteString(token)
					// Send immediately — no batching on backend side
					// Frontend handles rAF batching for smooth render
					ch <- models.WSMessage{Type: "token", Content: token}
				}
				if choice.FinishReason != nil && *choice.FinishReason != "" {
					answer := fullAnswer.String()
					c.History.UpdateLastAnswer(answer)
					ch <- models.WSMessage{Type: "done"}
					return
				}
			}
		}

		if err := scanner.Err(); err != nil && err != io.EOF {
			ch <- models.WSMessage{
				Type:  "error",
				Error: fmt.Sprintf("stream read error: %v", err),
			}
		}
	}()

	return ch, nil
}

// UpdateLastAnswer sets the answer for the most recent history turn.
func (h *ConversationHistory) UpdateLastAnswer(answer string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.turns) > 0 {
		h.turns[len(h.turns)-1].Answer = answer
	}
}
