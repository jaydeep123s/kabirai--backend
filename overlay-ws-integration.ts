/**
 * overlay-ws-integration.ts
 * ─────────────────────────────────────────────────────────────────────────────
 * Drop this into your Electron renderer (renderer.ts) to connect the overlay
 * to the Go backend over WebSocket.
 *
 * The Go server must be running:  go run ./cmd/server
 * Default address:                ws://localhost:8080/ws
 * ─────────────────────────────────────────────────────────────────────────────
 */

const WS_URL = "ws://localhost:8080/ws";
const RECONNECT_DELAY_MS = 3000;

let ws: WebSocket | null = null;
let currentMsgEl: HTMLDivElement | null = null;
let currentPara: HTMLParagraphElement | null = null;

function connectWebSocket(): void {
  ws = new WebSocket(WS_URL);

  ws.onopen = () => {
    console.log("[overlay-ws] connected to backend");
    updateStatus("listening");
  };

  ws.onmessage = (event: MessageEvent) => {
    const msg = JSON.parse(event.data) as { type: string; content?: string; error?: string };

    switch (msg.type) {
      case "token": {
        // First token of a new answer — create a fresh message block
        if (!currentMsgEl) {
          currentMsgEl = createMessageEl("assistant");
          currentPara = document.createElement("p");
          currentMsgEl.appendChild(currentPara);
          updateStatus("streaming");
        }
        if (currentPara) {
          currentPara.textContent += msg.content ?? "";
          scrollToBottom();
          addTokens(1);
        }
        break;
      }

      case "done": {
        currentMsgEl = null;
        currentPara = null;
        updateStatus("listening");
        break;
      }

      case "error": {
        console.error("[overlay-ws] error:", msg.error);
        currentMsgEl = null;
        currentPara = null;
        updateStatus("disconnected");
        break;
      }
    }
  };

  ws.onerror = (err) => {
    console.error("[overlay-ws] websocket error:", err);
  };

  ws.onclose = () => {
    console.warn(`[overlay-ws] disconnected — retrying in ${RECONNECT_DELAY_MS}ms`);
    updateStatus("disconnected");
    currentMsgEl = null;
    currentPara = null;
    setTimeout(connectWebSocket, RECONNECT_DELAY_MS);
  };
}

/**
 * Send a question to the Go backend.
 * The backend streams the AI response back token-by-token via onmessage above.
 */
export function askQuestion(question: string): void {
  if (!ws || ws.readyState !== WebSocket.OPEN) {
    console.warn("[overlay-ws] not connected");
    return;
  }
  // Reset active message
  currentMsgEl = null;
  currentPara = null;

  ws.send(JSON.stringify({ question }));
}

// Auto-connect when this module is loaded
connectWebSocket();
