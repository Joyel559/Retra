package nim

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"retrafull/internal/config"
	"retrafull/internal/core"
	"retrafull/pkg/retry"
)

type Client struct {
	httpClient *http.Client
	cfg        config.NIMConfig
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	MaxTokens   int           `json:"max_tokens"`
	Stream      bool          `json:"stream"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

func New(cfg config.NIMConfig) *Client {
	return &Client{httpClient: &http.Client{Timeout: 60 * time.Second}, cfg: cfg}
}

func (c *Client) Complete(ctx context.Context, messages []core.Message) (string, error) {
	payload := chatRequest{
		Model:       c.cfg.Model,
		Messages:    mapMessages(messages),
		Temperature: c.cfg.Temperature,
		MaxTokens:   c.cfg.MaxTokens,
		Stream:      false,
	}
	var out chatResponse
	err := retry.Do(ctx, 3, 300*time.Millisecond, func() error {
		resp, err := c.doRequest(ctx, payload)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			b, _ := io.ReadAll(resp.Body)
			return fmt.Errorf("nim status %d: %s", resp.StatusCode, string(b))
		}
		return json.NewDecoder(resp.Body).Decode(&out)
	})
	if err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", errors.New("nim: empty choices")
	}
	return out.Choices[0].Message.Content, nil
}

func (c *Client) Stream(ctx context.Context, messages []core.Message, onToken func(string)) error {
	payload := chatRequest{
		Model:       c.cfg.Model,
		Messages:    mapMessages(messages),
		Temperature: c.cfg.Temperature,
		MaxTokens:   c.cfg.MaxTokens,
		Stream:      true,
	}
	resp, err := c.doRequest(ctx, payload)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("nim status %d: %s", resp.StatusCode, string(b))
	}
	return consumeSSE(resp.Body, onToken)
}

func (c *Client) doRequest(ctx context.Context, payload chatRequest) (*http.Response, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.Endpoint, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		var netErr net.Error
		if errors.As(err, &netErr) {
			return nil, fmt.Errorf("nim network error to %s: %v; ensure NIM server is running and endpoint is correct", c.cfg.Endpoint, err)
		}
		return nil, fmt.Errorf("nim request failed to %s: %v", c.cfg.Endpoint, err)
	}
	return resp, nil
}

func mapMessages(messages []core.Message) []chatMessage {
	out := make([]chatMessage, 0, len(messages))
	for _, m := range messages {
		out = append(out, chatMessage{Role: string(m.Role), Content: m.Content})
	}
	return out
}

func consumeSSE(r io.Reader, onToken func(string)) error {
	s := bufio.NewScanner(r)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			return nil
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			continue
		}
		if len(chunk.Choices) > 0 && chunk.Choices[0].Delta.Content != "" {
			onToken(chunk.Choices[0].Delta.Content)
		}
	}
	return s.Err()
}
