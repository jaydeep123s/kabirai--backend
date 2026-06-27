# Overlay Backend — Go Streaming Server

A lean Go backend that accepts questions via WebSocket or REST, calls the
Together AI API with streaming enabled, and fans the token stream out to
clients in real time.

---

## Architecture

```
Electron Overlay (renderer.ts)
        │  WebSocket  ws://localhost:8080/ws
        ▼
┌─────────────────────────────┐
│  Go Backend  :8080          │
│                             │
│  POST /ask   (SSE/REST)     │  ◄── curl / Postman
│  GET  /ws    (WebSocket)    │  ◄── Electron overlay
│  GET  /health               │
│                             │
│  internal/ai/client.go      │
│    └─ HTTP SSE stream ──────┼──► Together AI API
└─────────────────────────────┘         (Qwen2.5-72B)
```

---

## Project Structure

```
overlay-backend/
├── cmd/server/
│   └── main.go                  # Entry point, HTTP server, routing
├── internal/
│   ├── ai/
│   │   └── client.go            # Together AI SSE streaming client
│   ├── config/
│   │   └── config.go            # Env / .env loader
│   └── ws/
│       ├── handler.go           # WebSocket upgrade + stream fan-out
│       └── rest.go              # POST /ask SSE endpoint + CORS + health
├── pkg/models/
│   └── models.go                # Shared request/response types
├── overlay-ws-integration.ts    # Drop-in snippet for Electron renderer.ts
├── .env.example                 # Copy → .env and fill in your key
├── .gitignore
├── go.mod
├── go.sum
└── README.md
```

---

## Quick Start

### 1 — Prerequisites

- [Go 1.22+](https://go.dev/dl/)
- A Together AI account + API key: https://api.together.xyz/settings/api-keys

### 2 — Set your API key

**Mac / Linux**
```bash
cp .env.example .env
# edit .env and set TOGETHER_AI_API_KEY=sk-...
```

**Windows (Command Prompt)**
```cmd
copy .env.example .env
notepad .env
```

**Or export inline (no .env file needed)**
```bash
# Mac/Linux
export TOGETHER_AI_API_KEY=your_key_here

# Windows CMD
set TOGETHER_AI_API_KEY=your_key_here

# Windows PowerShell
$env:TOGETHER_AI_API_KEY="your_key_here"
```

### 3 — Download dependencies & run

```bash
go mod tidy
go run ./cmd/server
```

You should see:
```
listening on http://localhost:8080
  WebSocket : ws://localhost:8080/ws
  REST/SSE  : POST http://localhost:8080/ask
  Health    : GET  http://localhost:8080/health
```

---

## Testing with curl (no frontend needed)

```bash
curl -N -X POST http://localhost:8080/ask \
     -H "Content-Type: application/json" \
     -d '{"question":"Explain the difference between a mutex and a channel in Go"}'
```

You will see tokens stream in as SSE events:
```
event: token
data: •

event: token
data:  Use

event: token
data:  a
...
event: done
data:
```

## Testing with Postman

1. New request → **POST** `http://localhost:8080/ask`
2. Body → raw → JSON:  `{"question": "What is a binary search tree?"}`
3. Send — watch the response stream in the body panel.

---

## Connecting the Electron Overlay

1. Copy `overlay-ws-integration.ts` into your Electron project's `src/renderer/` folder.
2. In `renderer.ts`, add at the bottom:

```typescript
import { askQuestion, connectWebSocket } from "./overlay-ws-integration";

// Wire the "Connect" button
connectBtn.addEventListener("click", () => {
  connectWebSocket();
});

// Wire a real input — e.g. from a speech-to-text callback
window.addEventListener("speech-result", (e: CustomEvent) => {
  askQuestion(e.detail.transcript);
});
```

3. Start the Go backend, then start Electron. The status dot will turn green
   when the WebSocket handshake succeeds.

---

## Build a standalone binary

```bash
# Current platform
go build -o bin/overlay-server ./cmd/server

# Windows from Mac/Linux
GOOS=windows GOARCH=amd64 go build -o bin/overlay-server.exe ./cmd/server

# Linux from Windows (Git Bash / WSL)
GOOS=linux GOARCH=amd64 go build -o bin/overlay-server ./cmd/server
```

---

## Configuration reference

| Variable             | Default                          | Description               |
|----------------------|----------------------------------|---------------------------|
| `TOGETHER_AI_API_KEY`| —  *(required)*                  | Together AI API key       |
| `SERVER_PORT`        | `8080`                           | HTTP / WebSocket port     |

Model is hardcoded in `internal/config/config.go`:
```go
Model: "Qwen/Qwen2.5-72B-Instruct-Turbo",
```
Swap to `"Qwen/Qwen2.5-Coder-72B-Instruct"` for heavier coding questions.

---

## License

MIT
