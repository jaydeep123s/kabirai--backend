// Package rag provides the in-memory context store for RAG injection.
// It stores the user's resume and job description, and builds the enriched
// system prompt that ai.Client already reads from config.Config.SystemPrompt.
package rag

import (
	"fmt"
	"sync"
)

// Store holds resume + JD text, thread-safe for concurrent handler access.
type Store struct {
	mu             sync.RWMutex
	userResume     string
	jobDescription string

	// basePrompt is the original system prompt from config (never mutated).
	basePrompt string
}

// New returns an empty Store seeded with the static system prompt from config.
func New(basePrompt string) *Store {
	return &Store{basePrompt: basePrompt}
}

// SetResume stores the candidate's resume text.
func (s *Store) SetResume(text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.userResume = text
}

// SetJobDescription stores the target job description text.
func (s *Store) SetJobDescription(text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobDescription = text
}

// GetResume returns the current resume text.
func (s *Store) GetResume() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.userResume
}

// GetJobDescription returns the current JD text.
func (s *Store) GetJobDescription() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.jobDescription
}

// Status returns whether each RAG field is populated (for /api/context-status).
func (s *Store) Status() (resumeLoaded, jdLoaded bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.userResume != "", s.jobDescription != ""
}

// BuildSystemPrompt returns the base prompt, optionally enriched with the
// RAG context block if resume or JD have been uploaded.
func (s *Store) BuildSystemPrompt() string {
	s.mu.RLock()
	resume := s.userResume
	jd := s.jobDescription
	s.mu.RUnlock()

	if resume == "" && jd == "" {
		return s.basePrompt
	}

	ctx := "\n\n[CONTEXT]\n"
	if resume != "" {
		ctx += fmt.Sprintf("User's Resume:\n%s\n\n", resume)
	}
	if jd != "" {
		ctx += fmt.Sprintf("Target Job Description:\n%s\n", jd)
	}
	ctx += "[END OF CONTEXT]\n"
	ctx += "Integrate the user's resume naturally if the question asks about past experiences or projects."

	return s.basePrompt + ctx
}
