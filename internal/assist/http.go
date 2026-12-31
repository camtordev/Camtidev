package assist

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// HTTP is a model behind the API of chat completions, which Ollama, OpenRouter, LM Studio, vLLM and OpenAI share.
type HTTP struct {
	URL   string // URL is the base of the API, such as http://localhost:11434/v1.
	Model string
	Key   string // Key is empty for a local model.
}

// Name returns the name of the model.
func (h HTTP) Name() string { return h.Model }

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Ask sends one question. The address is the one that the user gave, and no other.
func (h HTTP) Ask(ctx context.Context, system, user string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	body, err := json.Marshal(map[string]any{"model": h.Model, "temperature": 0,
		"response_format": map[string]string{"type": "json_object"},
		"messages":        []message{{"system", system}, {"user", user}}})
	if err != nil {
		return "", fmt.Errorf("assist: request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(h.URL, "/")+"/chat/completions",
		bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("assist: request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if h.Key != "" {
		req.Header.Set("Authorization", "Bearer "+h.Key)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("assist: ask %s: %w", h.Model, err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return "", fmt.Errorf("assist: answer of %s: %w", h.Model, err)
	}
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("assist: %s answered %s", h.Model, res.Status)
	}
	var out struct {
		Choices []struct{ Message message }
	}
	if err := json.Unmarshal(data, &out); err != nil || len(out.Choices) == 0 {
		return "", fmt.Errorf("assist: %s did not answer as expected", h.Model)
	}
	return out.Choices[0].Message.Content, nil
}
