package models

// ── Inbound (from Electron frontend / Postman / curl) ────────────────────────

// QuestionRequest is the JSON body accepted by POST /ask and the WebSocket.
type QuestionRequest struct {
	Question string `json:"question"`
	Speaker  string `json:"speaker"` // "interviewer" | "candidate" | "auto"
}

// ConversationTurn holds one exchange in the interview session.
type ConversationTurn struct {
	Speaker string `json:"speaker"` // "Interviewer" | "Candidate"
	Text    string `json:"text"`
	Answer  string `json:"answer,omitempty"` // AI answer for this turn
}

// ── Together AI wire types ────────────────────────────────────────────────────

// TogetherRequest is the payload sent to the Together AI chat-completions API.
type TogetherRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Stream   bool      `json:"stream"`
	// Together AI honours OpenAI-compatible sampling params
	MaxTokens   int     `json:"max_tokens,omitempty"`
	Temperature float64 `json:"temperature,omitempty"`
	TopP        float64 `json:"top_p,omitempty"`
}

// Message is a single chat message (system / user / assistant).
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ── SSE delta types (Together AI streaming response) ─────────────────────────

// StreamChunk is one SSE data frame from Together AI.
type StreamChunk struct {
	ID      string   `json:"id"`
	Object  string   `json:"object"`
	Created int64    `json:"created"`
	Model   string   `json:"model"`
	Choices []Choice `json:"choices"`
}

// Choice holds the per-token delta.
type Choice struct {
	Index        int         `json:"index"`
	Delta        Delta       `json:"delta"`
	FinishReason *string     `json:"finish_reason"`
	Logprobs     interface{} `json:"logprobs"`
}

// Delta carries the new text token(s) for this chunk.
type Delta struct {
	Role    string `json:"role,omitempty"`
	Content string `json:"content,omitempty"`
}

// ── Outbound (to Electron frontend over WebSocket) ───────────────────────────

// WSMessage is the JSON envelope sent to the Electron overlay over WebSocket.
type WSMessage struct {
	// "token" | "done" | "error" | "history"
	Type    string `json:"type"`
	Content string `json:"content,omitempty"`
	Error   string `json:"error,omitempty"`
	// For "history" type
	History []ConversationTurn `json:"history,omitempty"`
}
