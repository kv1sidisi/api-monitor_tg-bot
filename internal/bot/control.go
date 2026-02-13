package bot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

const baseURL = "https://api.telegram.org"

type Stopper interface {
	Stop()
}

type Client interface {
	SendMessage(ctx context.Context, chatID int64, text string) error
	GetUpdates(ctx context.Context, offset int64) ([]Update, int64, error)
}

type APIClient struct {
	token  string
	client *http.Client
	logger *slog.Logger
}

type Control struct {
	api           Client
	allowedUserID int64
	stopper       Stopper
	logger        *slog.Logger
}

type sendMessageRequest struct {
	ChatID                int64  `json:"chat_id"`
	Text                  string `json:"text"`
	DisableWebPagePreview bool   `json:"disable_web_page_preview"`
}

type getUpdatesRequest struct {
	Offset         int64 `json:"offset"`
	TimeoutSeconds int   `json:"timeout"`
	AllowedUpdates any   `json:"allowed_updates,omitempty"`
}

type responseEnvelope[T any] struct {
	OK          bool   `json:"ok"`
	Description string `json:"description"`
	Result      T      `json:"result"`
	ErrorCode   int    `json:"error_code"`
	Parameters  struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

type Update struct {
	UpdateID int64    `json:"update_id"`
	Message  *Message `json:"message,omitempty"`
}

type Message struct {
	MessageID int    `json:"message_id"`
	Text      string `json:"text,omitempty"`
	Chat      Chat   `json:"chat"`
	From      *User  `json:"from,omitempty"`
}

type Chat struct {
	ID int64 `json:"id"`
}

type User struct {
	ID int64 `json:"id"`
}

func NewAPIClient(token string, logger *slog.Logger) *APIClient {
	if logger == nil {
		logger = slog.Default()
	}
	return &APIClient{
		token: token,
		client: &http.Client{
			Timeout: 45 * time.Second,
		},
		logger: logger,
	}
}

func NewControl(api Client, allowedUserID int64, stopper Stopper, logger *slog.Logger) *Control {
	if logger == nil {
		logger = slog.Default()
	}
	return &Control{
		api:           api,
		allowedUserID: allowedUserID,
		stopper:       stopper,
		logger:        logger,
	}
}

func (c *APIClient) SendMessage(ctx context.Context, chatID int64, text string) error {
	reqBody := sendMessageRequest{
		ChatID:                chatID,
		Text:                  text,
		DisableWebPagePreview: true,
	}

	const maxRetries = 5
	for attempt := 0; attempt < maxRetries; attempt++ {
		var envelope responseEnvelope[json.RawMessage]
		if err := c.callJSON(ctx, "sendMessage", reqBody, &envelope); err != nil {
			return err
		}
		if envelope.OK {
			return nil
		}
		if envelope.ErrorCode == http.StatusTooManyRequests && envelope.Parameters.RetryAfter > 0 {
			wait := time.Duration(envelope.Parameters.RetryAfter) * time.Second
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(wait):
			}
			continue
		}
		return fmt.Errorf("sendMessage failed: %s", envelope.Description)
	}
	return fmt.Errorf("sendMessage exceeded max retries")
}

func (c *APIClient) GetUpdates(ctx context.Context, offset int64) ([]Update, int64, error) {
	reqBody := getUpdatesRequest{
		Offset:         offset,
		TimeoutSeconds: 30,
	}
	var envelope responseEnvelope[[]Update]
	if err := c.callJSON(ctx, "getUpdates", reqBody, &envelope); err != nil {
		return nil, offset, err
	}
	if !envelope.OK {
		if envelope.ErrorCode == http.StatusTooManyRequests && envelope.Parameters.RetryAfter > 0 {
			wait := time.Duration(envelope.Parameters.RetryAfter) * time.Second
			select {
			case <-ctx.Done():
				return nil, offset, ctx.Err()
			case <-time.After(wait):
			}
			return nil, offset, nil
		}
		return nil, offset, fmt.Errorf("getUpdates failed: %s", envelope.Description)
	}

	nextOffset := offset
	for _, update := range envelope.Result {
		if update.UpdateID >= nextOffset {
			nextOffset = update.UpdateID + 1
		}
	}
	return envelope.Result, nextOffset, nil
}

func (c *APIClient) callJSON(ctx context.Context, method string, payload any, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	url := fmt.Sprintf("%s/bot%s/%s", baseURL, c.token, method)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	if err := json.Unmarshal(responseBody, out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

func (c *Control) Run(ctx context.Context) error {
	var offset int64

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		updates, nextOffset, err := c.api.GetUpdates(ctx, offset)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			c.logger.Error("getUpdates failed", "err", err)
			time.Sleep(2 * time.Second)
			continue
		}
		offset = nextOffset

		for _, update := range updates {
			if err := c.handleUpdate(ctx, update); err != nil {
				c.logger.Error("update handling failed", "err", err)
			}
		}
	}
}

func (c *Control) handleUpdate(ctx context.Context, update Update) error {
	if update.Message == nil || update.Message.From == nil {
		return nil
	}

	messageText := strings.TrimSpace(update.Message.Text)
	if !strings.HasPrefix(messageText, "/stop") {
		return nil
	}

	fromID := update.Message.From.ID
	chatID := update.Message.Chat.ID
	if fromID != c.allowedUserID {
		return c.api.SendMessage(ctx, chatID, "unauthorized")
	}

	c.stopper.Stop()
	return c.api.SendMessage(ctx, chatID, "stopped")
}
