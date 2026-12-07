// Package mail reads the messages the mail catcher (Mailpit) captured, so the exploration can follow recovery
// links and read verification codes (HU-SIM-03). Nothing leaves the sandbox: the application sends to the catcher.
package mail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// ErrNoMessage is returned when no captured message matches.
var ErrNoMessage = errors.New("mail: no matching message")

// Message is a captured email.
type Message struct {
	ID      string
	Subject string
	To      []string
	Body    string
	// Links are the URLs of the body in order of appearance, without repeats.
	Links []string
	// Codes are the numeric codes of 4 to 8 digits found in the text, in order of appearance.
	Codes []string
}

// Client talks to the REST API of the catcher.
type Client struct {
	base string
	http *http.Client
}

// New creates a client for the catcher at base (for example "http://127.0.0.1:8025"). A nil client uses
// http.DefaultClient.
func New(base string, client *http.Client) *Client {
	if client == nil {
		client = http.DefaultClient
	}
	return &Client{base: strings.TrimSuffix(base, "/"), http: client}
}

type listResponse struct {
	Messages []struct {
		ID      string `json:"ID"`
		Subject string `json:"Subject"`
	} `json:"messages"`
}

type messageResponse struct {
	ID      string `json:"ID"`
	Subject string `json:"Subject"`
	Text    string `json:"Text"`
	HTML    string `json:"HTML"`
	To      []struct {
		Address string `json:"Address"`
	} `json:"To"`
}

// List returns the captured messages, newest first, with their contents.
func (c *Client) List(ctx context.Context) ([]Message, error) {
	var l listResponse
	if err := c.get(ctx, "/api/v1/messages", &l); err != nil {
		return nil, err
	}
	out := make([]Message, 0, len(l.Messages))
	for _, m := range l.Messages {
		full, err := c.Get(ctx, m.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, full)
	}
	return out, nil
}

// Get reads one message.
func (c *Client) Get(ctx context.Context, id string) (Message, error) {
	var m messageResponse
	if err := c.get(ctx, "/api/v1/message/"+url.PathEscape(id), &m); err != nil {
		return Message{}, err
	}
	return parse(m), nil
}

// Latest returns the newest message whose subject contains subject (any when empty).
func (c *Client) Latest(ctx context.Context, subject string) (Message, error) {
	msgs, err := c.List(ctx)
	if err != nil {
		return Message{}, err
	}
	for _, m := range msgs {
		if strings.Contains(strings.ToLower(m.Subject), strings.ToLower(subject)) {
			return m, nil
		}
	}
	return Message{}, ErrNoMessage
}

// Clear deletes every captured message.
func (c *Client) Clear(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.base+"/api/v1/messages", nil)
	if err != nil {
		return fmt.Errorf("mail: clear: %w", err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("mail: clear: %w", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("mail: clear: status %d", resp.StatusCode)
	}
	return nil
}

func (c *Client) get(ctx context.Context, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return fmt.Errorf("mail: %s: %w", path, err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("mail: %s: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("mail: %s: status %d", path, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("mail: %s: %w", path, err)
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("mail: %s: %w", path, err)
	}
	return nil
}

var (
	linkRe = regexp.MustCompile(`https?://[^\s"'<>)\]]+`)
	codeRe = regexp.MustCompile(`\b\d{4,8}\b`)
)

func parse(m messageResponse) Message {
	body := m.Text
	if body == "" {
		body = m.HTML
	}
	msg := Message{ID: m.ID, Subject: m.Subject, Body: body}
	for _, t := range m.To {
		msg.To = append(msg.To, t.Address)
	}
	seen := map[string]bool{}
	for _, src := range []string{m.Text, m.HTML} {
		for _, l := range linkRe.FindAllString(src, -1) {
			l = strings.TrimRight(l, ".,;")
			if !seen[l] {
				seen[l] = true
				msg.Links = append(msg.Links, l)
			}
		}
	}
	plain := linkRe.ReplaceAllString(body, " ")
	msg.Codes = codeRe.FindAllString(plain, -1)
	return msg
}
