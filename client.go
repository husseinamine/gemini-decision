// Package decision is a small client for Google's Gemini Decisions API
// (model gemini-decision-1). It sends typed questions (yes/no, choice, score)
// about text, image, audio, video or PDF input and returns calibrated
// probabilities.
package decision

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

// DefaultBaseURL is the v1beta Gemini API root.
const DefaultBaseURL = "https://generativelanguage.googleapis.com/v1beta"

// Client calls the Decisions API. The zero value is not usable; use NewClient.
type Client struct {
	APIKey     string
	BaseURL    string
	Model      string
	HTTPClient *http.Client
}

// Option configures a Client.
type Option func(*Client)

// WithAPIKey sets the API key instead of reading it from the environment.
func WithAPIKey(k string) Option { return func(c *Client) { c.APIKey = k } }

// WithBaseURL overrides the API root (useful for tests or proxies).
func WithBaseURL(u string) Option { return func(c *Client) { c.BaseURL = strings.TrimRight(u, "/") } }

// WithModel overrides the model ID.
func WithModel(m string) Option { return func(c *Client) { c.Model = m } }

// WithHTTPClient sets the HTTP client.
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.HTTPClient = h } }

// ErrNoAPIKey is returned when no key is given and none is in the environment.
var ErrNoAPIKey = errors.New("decision: no API key: set GEMINI_API_KEY (or GEMINI_KEY / GOOGLE_API_KEY) or use WithAPIKey")

// NewClient builds a client. The API key comes from WithAPIKey, else
// GEMINI_API_KEY, else GEMINI_KEY, else GOOGLE_API_KEY.
func NewClient(opts ...Option) (*Client, error) {
	c := &Client{
		BaseURL:    DefaultBaseURL,
		Model:      DefaultModel,
		HTTPClient: &http.Client{Timeout: 60 * time.Second},
	}
	for _, o := range opts {
		o(c)
	}
	if c.APIKey == "" {
		c.APIKey = os.Getenv("GEMINI_API_KEY")
	}
	if c.APIKey == "" {
		c.APIKey = os.Getenv("GEMINI_KEY")
	}
	if c.APIKey == "" {
		c.APIKey = os.Getenv("GOOGLE_API_KEY")
	}
	if c.APIKey == "" {
		return nil, ErrNoAPIKey
	}
	return c, nil
}

// APIError is a non-2xx response from the API.
type APIError struct {
	StatusCode int
	// Code is the error code from the body, e.g. "safety", "prohibited_content",
	// "blocklist", "image_safety" or "content_blocked" for blocked input.
	Code    string
	Message string
	Body    string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("decision: HTTP %d (%s): %s", e.StatusCode, e.Code, e.Message)
	}
	return fmt.Sprintf("decision: HTTP %d: %s", e.StatusCode, e.Body)
}

// IsSafetyBlock reports whether the input was blocked by a safety filter.
func (e *APIError) IsSafetyBlock() bool {
	switch e.Code {
	case "safety", "prohibited_content", "blocklist", "image_safety", "content_blocked":
		return true
	}
	return false
}

// Decide sends one request. If req.Model is empty the client's model is used.
func (c *Client) Decide(ctx context.Context, req Request) (*Response, error) {
	if req.Model == "" {
		req.Model = c.Model
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("decision: encode request: %w", err)
	}
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/decisions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	hreq.Header.Set("Content-Type", "application/json")
	hreq.Header.Set("x-goog-api-key", c.APIKey)

	resp, err := c.HTTPClient.Do(hreq)
	if err != nil {
		return nil, fmt.Errorf("decision: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("decision: read response: %w", err)
	}
	if resp.StatusCode/100 != 2 {
		return nil, parseAPIError(resp.StatusCode, raw)
	}
	var out Response
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decision: decode response: %w", err)
	}
	return &out, nil
}

// Ask is a shortcut for a single question. It returns that question's answer.
func (c *Client) Ask(ctx context.Context, q Question, input ...Content) (Answer, error) {
	const key = "q"
	resp, err := c.Decide(ctx, Request{Input: input, Questions: map[string]Question{key: q}})
	if err != nil {
		return Answer{}, err
	}
	a, ok := resp.Answers[key]
	if !ok {
		return Answer{}, errors.New("decision: answer missing from response")
	}
	return a, nil
}

func parseAPIError(status int, raw []byte) error {
	e := &APIError{StatusCode: status, Body: string(raw)}
	var env struct {
		Error struct {
			Code    any    `json:"code"`
			Message string `json:"message"`
			Status  string `json:"status"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &env) == nil {
		e.Message = env.Error.Message
		switch v := env.Error.Code.(type) {
		case string:
			e.Code = v
		case float64:
			e.Code = env.Error.Status
			if e.Code == "" {
				e.Code = fmt.Sprintf("%d", int(v))
			}
		}
	}
	return e
}

var keyRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Validate checks the documented limits before a request is sent.
func (r Request) Validate() error {
	if r.Model == "" {
		return errors.New("decision: model is required")
	}
	if len(r.Input) == 0 {
		return errors.New("decision: input is required")
	}
	if n := len(r.Questions); n < 1 || n > 1000 {
		return fmt.Errorf("decision: need 1 to 1000 questions, got %d", n)
	}
	for k, q := range r.Questions {
		if !keyRE.MatchString(k) {
			return fmt.Errorf("decision: question key %q must match [A-Za-z0-9_-] and be at most 64 chars", k)
		}
		if strings.TrimSpace(q.Instructions) == "" {
			return fmt.Errorf("decision: question %q: instructions are required", k)
		}
		switch q.Type {
		case TypeYesNo:
		case TypeChoice:
			opts, ok := q.Criteria.(map[string]string)
			if !ok || len(opts) < 2 || len(opts) > 255 {
				return fmt.Errorf("decision: question %q: choice needs 2 to 255 options", k)
			}
		case TypeScore:
			lv, ok := q.Criteria.([]string)
			if !ok || len(lv) < 2 || len(lv) > 255 {
				return fmt.Errorf("decision: question %q: score needs 2 to 255 levels", k)
			}
			for i, l := range lv {
				if strings.TrimSpace(l) == "" {
					return fmt.Errorf("decision: question %q: score level %d is empty", k, i)
				}
			}
		default:
			return fmt.Errorf("decision: question %q: unknown type %q", k, q.Type)
		}
	}
	return nil
}
