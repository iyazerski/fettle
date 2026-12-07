package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

func streamCompat(ctx context.Context, client *http.Client, base, key string, ask Ask, effort *Effort, onDelta func(string)) error {
	model, err := ask.requireModel()
	if err != nil {
		return err
	}
	payload := map[string]any{
		"model":  model,
		"stream": true,
		"messages": []map[string]string{
			{"role": "system", "content": ask.System},
			{"role": "user", "content": ask.Text},
		},
	}
	if effort != nil {
		payload["reasoning_effort"] = string(*effort)
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent())
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	resp, err = checkResponse(resp)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return readSSE(resp.Body, func(data string) (sseFlow, error) {
		if data == "[DONE]" {
			return sseDone, nil
		}
		var ev struct {
			Error   any `json:"error"`
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				FinishReason *string `json:"finish_reason"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			return sseMore, err
		}
		if ev.Error != nil {
			return sseMore, fmt.Errorf("%s", extractErrorMessage(data))
		}
		if len(ev.Choices) > 0 {
			c := ev.Choices[0]
			if c.Delta.Content != "" && onDelta != nil {
				onDelta(c.Delta.Content)
			}
			if c.FinishReason != nil {
				if *c.FinishReason == "stop" {
					return sseDone, nil
				}
				return sseMore, fmt.Errorf("the answer was cut off (%s)", *c.FinishReason)
			}
		}
		return sseMore, nil
	})
}

func compatModels(ctx context.Context, client *http.Client, base, key string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent())
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	resp, err = checkResponse(resp)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, err
	}
	out := make([]string, len(list.Data))
	for i, m := range list.Data {
		out[i] = m.ID
	}
	return out, nil
}
