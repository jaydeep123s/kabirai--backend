package ws

// rag_handlers.go — REST endpoints for RAG context upload.
// Kept in the ws package so they share Handler's structure and ServeCORS helper.
//
//   POST /api/upload-resume   → stores resume in rag.Store
//   POST /api/upload-jd      → stores JD in rag.Store
//   GET  /api/context-status → returns which fields are loaded

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/overlay/backend/internal/rag"
)

// RAGHandler wraps the rag.Store and exposes HTTP handlers for context upload.
type RAGHandler struct {
	store *rag.Store
}

// NewRAGHandler creates a RAGHandler backed by the given store.
func NewRAGHandler(store *rag.Store) *RAGHandler {
	return &RAGHandler{store: store}
}

// uploadPayload is the JSON body accepted by both upload endpoints.
type uploadPayload struct {
	Text string `json:"text"`
}

// ServeUploadResume handles POST /api/upload-resume.
// Accepts: application/json → {"text":"..."} or plain text body.
func (h *RAGHandler) ServeUploadResume(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	text, err := readText(r)
	if err != nil {
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(text) == "" {
		http.Error(w, `{"error":"text must not be empty"}`, http.StatusBadRequest)
		return
	}

	h.store.SetResume(text)
	log.Printf("[rag] resume stored (%d chars)", len(text))

	writeJSON(w, map[string]string{"status": "ok", "message": "Resume uploaded successfully"})
}

// ServeUploadJD handles POST /api/upload-jd.
func (h *RAGHandler) ServeUploadJD(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	text, err := readText(r)
	if err != nil {
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(text) == "" {
		http.Error(w, `{"error":"text must not be empty"}`, http.StatusBadRequest)
		return
	}

	h.store.SetJobDescription(text)
	log.Printf("[rag] job description stored (%d chars)", len(text))

	writeJSON(w, map[string]string{"status": "ok", "message": "Job description uploaded successfully"})
}

// ServeContextStatus handles GET /api/context-status.
func (h *RAGHandler) ServeContextStatus(w http.ResponseWriter, r *http.Request) {
	resumeLoaded, jdLoaded := h.store.Status()
	writeJSON(w, map[string]bool{
		"resumeLoaded": resumeLoaded,
		"jdLoaded":     jdLoaded,
	})
}

// ── helpers ───────────────────────────────────────────────────────────────────

func readText(r *http.Request) (string, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20)) // 1 MB cap
	if err != nil {
		return "", err
	}
	defer r.Body.Close()

	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		var p uploadPayload
		if err := json.Unmarshal(body, &p); err != nil {
			return "", err
		}
		return p.Text, nil
	}

	return string(body), nil
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	json.NewEncoder(w).Encode(v)
}
