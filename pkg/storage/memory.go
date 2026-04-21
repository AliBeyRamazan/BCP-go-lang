package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"brain/pkg/types"
)

type memoryEntry struct {
	SessionID string    `json:"session_id"`
	Role      string    `json:"role"`
	Content   string    `json:"content"`
	Timestamp time.Time `json:"timestamp"`
}

type SimpleMemoryStore struct {
	mu      sync.RWMutex
	data    map[string][]memoryEntry
	codec   *ZstdCodec
	baseDir string
}

func NewSimpleMemoryStore() *SimpleMemoryStore {
	codec, _ := NewZstdCodec()
	return &SimpleMemoryStore{
		data:  make(map[string][]memoryEntry),
		codec: codec,
	}
}

func NewPersistentMemoryStore(baseDir string) (*SimpleMemoryStore, error) {
	codec, err := NewZstdCodec()
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(baseDir, 0755); err != nil {
		return nil, err
	}

	store := &SimpleMemoryStore{
		data:    make(map[string][]memoryEntry),
		codec:   codec,
		baseDir: baseDir,
	}

	if err := store.loadFromDisk(); err != nil {
		return nil, err
	}

	return store, nil
}

func (s *SimpleMemoryStore) Store(ctx context.Context, sessionID, role, content string) error {
	sessionKey := resolveStorageSessionID(ctx, sessionID)
	entry := memoryEntry{
		SessionID: sessionKey,
		Role:      role,
		Content:   content,
		Timestamp: time.Now(),
	}

	s.mu.Lock()
	s.data[sessionKey] = append(s.data[sessionKey], entry)
	snapshot := append([]memoryEntry(nil), s.data[sessionKey]...)
	s.mu.Unlock()

	if s.baseDir != "" {
		if err := s.persistSession(sessionKey, snapshot); err != nil {
			return err
		}
	}

	return nil
}

func (s *SimpleMemoryStore) Retrieve(ctx context.Context, sessionID string, limit int) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	history := s.data[resolveStorageSessionID(ctx, sessionID)]
	if len(history) == 0 {
		return "", nil
	}
	if limit <= 0 {
		limit = 1
	}

	start := len(history) - limit
	if start < 0 {
		start = 0
	}

	parts := make([]string, 0, len(history[start:]))
	for _, entry := range history[start:] {
		parts = append(parts, fmt.Sprintf("%s: %s", entry.Role, entry.Content))
	}
	return strings.Join(parts, "\n"), nil
}

func (s *SimpleMemoryStore) Search(ctx context.Context, query string, topK int) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if topK <= 0 {
		topK = 1
	}

	queryTokens := tokenize(query)
	if len(queryTokens) == 0 {
		return "", nil
	}

	type scoredResult struct {
		entry memoryEntry
		score int
	}

	tenantID := types.TenantFromContext(ctx)
	results := make([]scoredResult, 0)
	for _, sessionEntries := range s.data {
		for _, entry := range sessionEntries {
			if tenantID != "" && !strings.HasPrefix(entry.SessionID, tenantID+"::") {
				continue
			}
			if isSearchExcludedContent(entry.Content) {
				continue
			}
			score := scoreEntry(queryTokens, entry.Content)
			if score == 0 {
				continue
			}
			results = append(results, scoredResult{entry: entry, score: score})
		}
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].score == results[j].score {
			return results[i].entry.Timestamp.After(results[j].entry.Timestamp)
		}
		return results[i].score > results[j].score
	})

	if len(results) == 0 {
		return "", nil
	}
	if topK > len(results) {
		topK = len(results)
	}

	parts := make([]string, 0, topK)
	for _, result := range results[:topK] {
		parts = append(parts, fmt.Sprintf("[%s] %s: %s", result.entry.SessionID, result.entry.Role, summarizeSearchContent(result.entry.Content)))
	}

	return strings.Join(parts, "\n"), nil
}

func (s *SimpleMemoryStore) loadFromDisk() error {
	pattern := filepath.Join(s.baseDir, "*.zst")
	files, err := filepath.Glob(pattern)
	if err != nil {
		return err
	}

	for _, path := range files {
		compressed, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		raw, err := s.codec.Decompress(compressed)
		if err != nil {
			return err
		}

		var entries []memoryEntry
		if err := json.Unmarshal(raw, &entries); err != nil {
			return err
		}
		if len(entries) == 0 {
			continue
		}

		sessionID := entries[0].SessionID
		s.data[sessionID] = append([]memoryEntry(nil), entries...)
	}

	return nil
}

func (s *SimpleMemoryStore) persistSession(sessionID string, entries []memoryEntry) error {
	raw, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}

	compressed, err := s.codec.Compress(raw)
	if err != nil {
		return err
	}

	path := filepath.Join(s.baseDir, safeSessionFilename(sessionID)+".zst")
	return os.WriteFile(path, compressed, 0644)
}

func safeSessionFilename(sessionID string) string {
	replacer := strings.NewReplacer(
		"\\", "_",
		"/", "_",
		":", "_",
		"*", "_",
		"?", "_",
		"\"", "_",
		"<", "_",
		">", "_",
		"|", "_",
	)
	cleaned := strings.TrimSpace(replacer.Replace(sessionID))
	if cleaned == "" {
		return "default"
	}
	return cleaned
}

func resolveStorageSessionID(ctx context.Context, sessionID string) string {
	tenantID := types.TenantFromContext(ctx)
	if tenantID == "" || strings.HasPrefix(sessionID, tenantID+"::") {
		return sessionID
	}
	return tenantID + "::" + sessionID
}

func scoreEntry(queryTokens []string, content string) int {
	contentLower := strings.ToLower(content)
	entryTokens := tokenize(content)
	entrySet := make(map[string]struct{}, len(entryTokens))
	for _, token := range entryTokens {
		entrySet[token] = struct{}{}
	}

	score := 0
	for _, token := range queryTokens {
		if _, ok := entrySet[token]; ok {
			score += 2
		}
		if strings.Contains(contentLower, token) {
			score++
		}
	}
	return score
}

func tokenize(input string) []string {
	fields := strings.FieldsFunc(strings.ToLower(input), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})

	seen := make(map[string]struct{}, len(fields))
	tokens := make([]string, 0, len(fields))
	for _, field := range fields {
		if field == "" {
			continue
		}
		if _, ok := seen[field]; ok {
			continue
		}
		seen[field] = struct{}{}
		tokens = append(tokens, field)
	}
	return tokens
}

func summarizeSearchContent(content string) string {
	content = strings.TrimSpace(content)
	content = strings.ReplaceAll(content, "\r", " ")
	content = strings.ReplaceAll(content, "\n", " ")
	content = strings.Join(strings.Fields(content), " ")

	if strings.HasPrefix(content, "Central Meta-Brain Final Report") {
		return "previous analytical report available"
	}
	if len(content) > 220 {
		content = content[:220] + "..."
	}
	return content
}

func isSearchExcludedContent(content string) bool {
	lower := strings.ToLower(strings.TrimSpace(content))
	switch {
	case strings.HasPrefix(lower, "central meta-brain final report"):
		return true
	case strings.HasPrefix(lower, "central fusion - initial synthesis report"):
		return true
	case strings.Contains(lower, "confidence matrix:"):
		return true
	case strings.Contains(lower, "risk matrix:"):
		return true
	case strings.Contains(lower, "evidence map:"):
		return true
	default:
		return false
	}
}
