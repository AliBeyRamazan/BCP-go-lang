package ml

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"brain/pkg/types"
)

type GeminiClient struct {
	APIKey         string
	Model          string
	Endpoint       string
	Provider       string
	Client         *http.Client
	Retries        int
	Temperature    float64
	TopP           float64
	MaxOutputToken int
}

func NewGeminiClient(apiKey string) *GeminiClient {
	return NewGeminiClientWithConfig(types.BrainConfig{GeminiAPIKey: apiKey})
}

func NewGeminiClientWithConfig(cfg types.BrainConfig) *GeminiClient {
	provider := strings.ToLower(strings.TrimSpace(cfg.GenerationProvider))
	if provider == "" {
		switch {
		case cfg.GeminiAPIKey != "":
			provider = "gemini"
		case cfg.ModelEndpoint != "":
			provider = "ollama"
		default:
			provider = "simulation"
		}
	}

	model := strings.TrimSpace(cfg.ModelName)
	if model == "" {
		model = "gemini-1.5-flash"
	}

	return &GeminiClient{
		APIKey:         cfg.GeminiAPIKey,
		Model:          model,
		Endpoint:       strings.TrimRight(cfg.ModelEndpoint, "/"),
		Provider:       provider,
		Client:         &http.Client{Timeout: resolveTimeout(cfg, 45*time.Second)},
		Retries:        resolveRetries(cfg.MaxRetries, 2),
		Temperature:    resolveFloat(cfg.GenerationTemperature, 0.25),
		TopP:           resolveFloat(cfg.GenerationTopP, 0.92),
		MaxOutputToken: resolveInt(cfg.GenerationMaxTokens, 1024),
	}
}

func (g *GeminiClient) Ask(ctx context.Context, prompt string) (string, error) {
	var lastErr error
	for attempt := 0; attempt <= g.Retries; attempt++ {
		response, retry, err := g.dispatch(ctx, prompt)
		if err == nil {
			return response, nil
		}
		lastErr = err
		if !retry || attempt == g.Retries {
			break
		}

		select {
		case <-time.After(time.Duration(attempt+1) * 400 * time.Millisecond):
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}

	if lastErr != nil {
		return "", lastErr
	}
	return simulateGeminiResponse(prompt), nil
}

func (g *GeminiClient) dispatch(ctx context.Context, prompt string) (string, bool, error) {
	switch g.Provider {
	case "gemini":
		return g.askGemini(ctx, prompt)
	case "ollama":
		return g.askOllama(ctx, prompt)
	case "openai":
		return g.askOpenAICompatible(ctx, prompt)
	case "auto":
		if g.APIKey != "" {
			if resp, retry, err := g.askGemini(ctx, prompt); err == nil {
				return resp, false, nil
			} else if !retry {
				return "", false, err
			}
		}
		if g.Endpoint != "" {
			if resp, retry, err := g.askOllama(ctx, prompt); err == nil {
				return resp, false, nil
			} else if !retry {
				return "", false, err
			}
			return g.askOpenAICompatible(ctx, prompt)
		}
		return simulateGeminiResponse(prompt), false, nil
	case "simulation":
		return simulateGeminiResponse(prompt), false, nil
	default:
		if g.Endpoint != "" {
			return g.askOllama(ctx, prompt)
		}
		if g.APIKey != "" {
			return g.askGemini(ctx, prompt)
		}
		return simulateGeminiResponse(prompt), false, nil
	}
}

func (g *GeminiClient) askGemini(ctx context.Context, prompt string) (string, bool, error) {
	if g.APIKey == "" {
		return "", false, fmt.Errorf("gemini api key is not configured")
	}

	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", g.Model, g.APIKey)
	reqBody, _ := json.Marshal(map[string]interface{}{
		"generationConfig": map[string]interface{}{
			"temperature":     g.Temperature,
			"topP":            g.TopP,
			"maxOutputTokens": g.MaxOutputToken,
		},
		"contents": []interface{}{
			map[string]interface{}{
				"parts": []interface{}{
					map[string]interface{}{"text": prompt},
				},
			},
		},
	})

	return g.doGeminiRequest(ctx, url, reqBody)
}

func (g *GeminiClient) doGeminiRequest(ctx context.Context, url string, reqBody []byte) (string, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBody))
	if err != nil {
		return "", false, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := g.Client.Do(req)
	if err != nil {
		return "", true, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= http.StatusBadRequest {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		retry := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= http.StatusInternalServerError
		return "", retry, fmt.Errorf("gemini: status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var result struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", false, err
	}
	if len(result.Candidates) > 0 && len(result.Candidates[0].Content.Parts) > 0 {
		return result.Candidates[0].Content.Parts[0].Text, false, nil
	}
	return "", false, fmt.Errorf("gemini: no response candidate")
}

func (g *GeminiClient) askOllama(ctx context.Context, prompt string) (string, bool, error) {
	if g.Endpoint == "" {
		return "", false, fmt.Errorf("ollama endpoint is not configured")
	}

	body, _ := json.Marshal(map[string]interface{}{
		"model":       g.Model,
		"prompt":      prompt,
		"stream":      false,
		"temperature": g.Temperature,
		"top_p":       g.TopP,
		"options": map[string]interface{}{
			"num_predict": g.MaxOutputToken,
		},
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.Endpoint+"/api/generate", bytes.NewReader(body))
	if err != nil {
		return "", false, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := g.Client.Do(req)
	if err != nil {
		return "", true, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= http.StatusBadRequest {
		payload, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		retry := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= http.StatusInternalServerError
		return "", retry, fmt.Errorf("ollama generate: status %d: %s", resp.StatusCode, strings.TrimSpace(string(payload)))
	}

	var result struct {
		Response string `json:"response"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", false, err
	}
	if strings.TrimSpace(result.Response) == "" {
		return "", false, fmt.Errorf("ollama generate: empty response")
	}
	return result.Response, false, nil
}

func (g *GeminiClient) askOpenAICompatible(ctx context.Context, prompt string) (string, bool, error) {
	if g.Endpoint == "" {
		return "", false, fmt.Errorf("openai-compatible endpoint is not configured")
	}

	body, _ := json.Marshal(map[string]interface{}{
		"model": g.Model,
		"messages": []map[string]string{
			{"role": "user", "content": prompt},
		},
		"temperature": g.Temperature,
		"top_p":       g.TopP,
		"max_tokens":  g.MaxOutputToken,
	})

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.Endpoint+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", false, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := g.Client.Do(req)
	if err != nil {
		return "", true, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= http.StatusBadRequest {
		payload, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		retry := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= http.StatusInternalServerError
		return "", retry, fmt.Errorf("openai-compatible generate: status %d: %s", resp.StatusCode, strings.TrimSpace(string(payload)))
	}

	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", false, err
	}
	if len(result.Choices) == 0 || strings.TrimSpace(result.Choices[0].Message.Content) == "" {
		return "", false, fmt.Errorf("openai-compatible generate: empty response")
	}
	return result.Choices[0].Message.Content, false, nil
}

func resolveTimeout(cfg types.BrainConfig, fallback time.Duration) time.Duration {
	if cfg.HTTPTimeout > 0 {
		return cfg.HTTPTimeout
	}
	return fallback
}

func resolveRetries(value, fallback int) int {
	if value >= 0 {
		return value
	}
	return fallback
}

func resolveFloat(value, fallback float64) float64 {
	if value > 0 {
		return value
	}
	return fallback
}

func resolveInt(value, fallback int) int {
	if value > 0 {
		return value
	}
	return fallback
}

func simulateGeminiResponse(prompt string) string {
	input := extractPromptValue(prompt, "Input:")
	if input == "" {
		input = extractPromptValue(prompt, "Input/Goal:")
	}
	if input == "" {
		input = extractPromptValue(prompt, "Information:")
	}

	switch {
	case strings.Contains(prompt, "Response must be a valid JSON with keys: sensory, pattern, thinking, memory, decision, planning, regulation."):
		payload := map[string]string{
			"sensory":    input,
			"pattern":    input,
			"thinking":   input,
			"memory":     input,
			"decision":   input,
			"planning":   input,
			"regulation": input,
		}
		data, _ := json.Marshal(payload)
		return string(data)
	case strings.Contains(prompt, "Respond with a numbered plan"):
		return "1. Clarify the objective.\n2. Use available context and memory.\n3. Execute the next safe action.\n4. Verify the result and adjust."
	case strings.Contains(prompt, "Decision Maker"):
		return "Select the balanced strategy, execute a reversible step, and re-evaluate after feedback."
	case strings.Contains(prompt, "Perception function"):
		return "Core signal detected: " + input
	case strings.Contains(prompt, "Regulation"):
		return "Maintain stable execution, avoid overload, and prefer reversible steps."
	case strings.Contains(prompt, "Evaluate the importance of this information"):
		return "Importance Level: Medium\nKnowledge Node: " + input
	default:
		if input == "" {
			input = strings.TrimSpace(prompt)
		}
		return "Offline simulation mode: " + input
	}
}

func extractPromptValue(prompt, marker string) string {
	index := strings.LastIndex(prompt, marker)
	if index == -1 {
		return ""
	}

	value := strings.TrimSpace(prompt[index+len(marker):])
	lines := strings.Split(value, "\n")
	if len(lines) == 0 {
		return ""
	}
	return strings.TrimSpace(lines[0])
}
