package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// The model provider's key is kept with the other secrets, under a name no webhook can have.
const geminiKey = "gemini:key"

const (
	aiModel        = "gemini-helium" // used until the owner names another
	aiPerDay       = 50              // calls a day until the owner sets another limit
	aiOutputTokens = 8192            // the most one answer may cost, thinking included
)

var geminiKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{20,200}$`)

type aiAnswer struct {
	Text  string `json:"text"`
	Model string `json:"model"`
	// Status is "completed", or "incomplete" when the answer was cut at the token limit.
	Status       string `json:"status"`
	InputTokens  int    `json:"input_tokens"`
	OutputTokens int    `json:"output_tokens"` // thinking included: it is billed as output
}

// askModel puts one question to the model. Nothing is kept on the provider's
// side, and no error from here carries the key.
func (p *Platform) askModel(ctx context.Context, key, model, system, prompt string) (aiAnswer, error) {
	question := map[string]any{"model": model, "input": prompt, "store": false,
		"generation_config": map[string]any{"max_output_tokens": aiOutputTokens, "thinking_level": "low"}}
	if system != "" {
		question["system_instruction"] = system
	}
	body, _ := json.Marshal(question)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.GeminiAPI+"/v1beta/interactions", bytes.NewReader(body))
	if err != nil {
		return aiAnswer{}, errors.New("the model's address is not usable")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", key)
	client := *p.Client
	client.Timeout = 2 * time.Minute // an answer takes longer than a message
	resp, err := client.Do(req)
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return aiAnswer{}, fmt.Errorf("the model could not be reached: %s", strings.ReplaceAll(err.Error(), key, "***"))
	}
	defer resp.Body.Close()
	var answer struct {
		Model  string `json:"model"`
		Status string `json:"status"`
		Steps  []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"steps"`
		Usage struct {
			Input   int `json:"total_input_tokens"`
			Output  int `json:"total_output_tokens"`
			Thought int `json:"total_thought_tokens"`
		} `json:"usage"`
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&answer)
	if resp.StatusCode != 200 {
		return aiAnswer{}, fmt.Errorf("the model refused (%d): %s", resp.StatusCode, clip(strings.ReplaceAll(answer.Error.Message, key, "***"), 300))
	}
	if err != nil {
		return aiAnswer{}, errors.New("the model's answer could not be read")
	}
	var text strings.Builder
	for _, step := range answer.Steps {
		for _, part := range step.Content {
			if step.Type == "model_output" && part.Type == "text" {
				text.WriteString(part.Text)
			}
		}
	}
	if answer.Status != "completed" && answer.Status != "incomplete" {
		return aiAnswer{}, fmt.Errorf("the model did not answer (status %q)", answer.Status)
	}
	return aiAnswer{Text: text.String(), Model: answer.Model, Status: answer.Status,
		InputTokens: answer.Usage.Input, OutputTokens: answer.Usage.Output + answer.Usage.Thought}, nil
}

// ai answers one question with the owner's model. Every call costs the owner,
// so there is a limit a day for the whole server.
func (p *Platform) ai(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Prompt string `json:"prompt"`
		System string `json:"system"`
	}
	if !p.decode(w, r, &in, MaxPayloadBytes) {
		return
	}
	if strings.TrimSpace(in.Prompt) == "" {
		p.fail(w, r, 422, "VALIDATION_FAILED", "Send a prompt.", false)
		return
	}
	key := p.Defs.Secret(geminiKey)
	if key == "" {
		p.fail(w, r, 409, "NOT_SET_UP", "Add a Gemini API key in Settings.", false)
		return
	}
	s := p.Defs.Settings()
	model, limit := s.AIModel, s.AIPerDay
	if model == "" {
		model = aiModel
	}
	if limit == 0 {
		limit = aiPerDay
	}
	// Counted before asking: a call that fails part way may still be billed.
	ok, err := p.Store.TakeAICall(limit)
	if err != nil {
		p.failed(w, r, err)
		return
	}
	if !ok {
		p.fail(w, r, 429, "DAILY_LIMIT", fmt.Sprintf("Today's %d model calls are used. The limit is in Settings.", limit), false)
		return
	}
	answer, err := p.askModel(r.Context(), key, model, in.System, in.Prompt)
	if err != nil {
		p.Log.Warn("model call", "err", err)
		p.fail(w, r, 502, "MODEL_FAILED", err.Error(), true)
		return
	}
	writeJSON(w, 200, envelope{Data: answer})
}
