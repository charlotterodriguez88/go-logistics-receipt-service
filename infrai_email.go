package receipt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const InfraiEmailSend = "https://api.infrai.cc/v1/email/send"

type EmailRequest struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	HTML    string `json:"html"`
}

type EmailResult struct {
	MessageID string `json:"message_id"`
}

type APIError struct {
	Code       string
	Message    string
	HTTPStatus int
}

func (e *APIError) Error() string {
	if e.Code == "" {
		return e.Message
	}
	return e.Code + ": " + e.Message
}

type envelope struct {
	OK       bool            `json:"ok"`
	Data     json.RawMessage `json:"data"`
	Error    *apiErrorBody   `json:"error"`
	Metadata json.RawMessage `json:"metadata"`
}

type apiErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Hint    string `json:"hint"`
}

type EmailClient struct {
	APIKey     string
	HTTPClient *http.Client
	Endpoint   string
	MaxRetries int
	Sleep      func(context.Context, time.Duration) error
}

func NewEmailClient(apiKey string) *EmailClient {
	return &EmailClient{
		APIKey: apiKey, HTTPClient: &http.Client{Timeout: 10 * time.Second},
		Endpoint: InfraiEmailSend, MaxRetries: 3, Sleep: sleepContext,
	}
}

func (c *EmailClient) Send(ctx context.Context, email EmailRequest, idempotencyKey string) (EmailResult, error) {
	if strings.TrimSpace(c.APIKey) == "" {
		return EmailResult{}, errors.New("INFRAI_API_KEY is required")
	}
	body, err := json.Marshal(email)
	if err != nil {
		return EmailResult{}, err
	}
	client := c.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	endpoint := c.Endpoint
	if endpoint == "" {
		endpoint = InfraiEmailSend
	}
	sleep := c.Sleep
	if sleep == nil {
		sleep = sleepContext
	}

	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return EmailResult{}, err
		}
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", idempotencyKey)

		res, err := client.Do(req)
		if err != nil {
			return EmailResult{}, fmt.Errorf("send email: %w", err)
		}
		raw, readErr := io.ReadAll(res.Body)
		res.Body.Close()
		if readErr != nil {
			return EmailResult{}, fmt.Errorf("read email response: %w", readErr)
		}

		var env envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			return EmailResult{}, fmt.Errorf("decode email response (HTTP %d): %w", res.StatusCode, err)
		}
		if !env.OK {
			apiErr := envelopeError(env.Error, res.StatusCode)
			if res.StatusCode == http.StatusTooManyRequests && attempt < c.MaxRetries {
				if err := sleep(ctx, retryDelay(res.Header.Get("Retry-After"), attempt)); err != nil {
					return EmailResult{}, err
				}
				continue
			}
			return EmailResult{}, apiErr
		}
		if res.StatusCode >= http.StatusInternalServerError {
			return EmailResult{}, fmt.Errorf("email transport returned HTTP %d", res.StatusCode)
		}
		var result EmailResult
		if err := json.Unmarshal(env.Data, &result); err != nil {
			return EmailResult{}, fmt.Errorf("decode email data: %w", err)
		}
		return result, nil
	}
}

func envelopeError(body *apiErrorBody, status int) error {
	if body == nil {
		return &APIError{Message: "request rejected", HTTPStatus: status}
	}
	message := body.Message
	if message == "" {
		message = body.Hint
	}
	return &APIError{Code: body.Code, Message: message, HTTPStatus: status}
}

func retryDelay(value string, attempt int) time.Duration {
	if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second
	}
	return time.Second << attempt
}

func sleepContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
