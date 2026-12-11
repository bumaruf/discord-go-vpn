// Package mail sends the emails provisiond writes to people: today only the login link.
package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
)

type Message struct {
	To      string
	Subject string
	HTML    string
	Text    string
}

type Sender interface {
	Send(ctx context.Context, m Message) error
}

const sendTimeout = 10 * time.Second

const resendURL = "https://api.resend.com/emails"

// Resend sends through the Resend HTTP API.
type Resend struct {
	APIKey string
	From   string
	Client *http.Client // nil means http.DefaultClient
	URL    string       // empty means the Resend API; tests point it elsewhere
}

func (r Resend) Send(ctx context.Context, m Message) error {
	body, err := json.Marshal(map[string]any{
		"from":    r.From,
		"to":      []string{m.To},
		"subject": m.Subject,
		"html":    m.HTML,
		"text":    m.Text,
	})
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	url := r.URL
	if url == "" {
		url = resendURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+r.APIKey)
	req.Header.Set("Content-Type", "application/json")

	client := r.Client
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		detail, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return fmt.Errorf("resend answered %d: %s", res.StatusCode, bytes.TrimSpace(detail))
	}
	return nil
}

// Log writes the message to the log instead of sending it, for a server without RESEND_API_KEY.
// The log then holds working login links, so it is only fit for testing.
type Log struct{}

func (Log) Send(_ context.Context, m Message) error {
	log.Printf("email not sent (no RESEND_API_KEY) to %s: %s\n%s", m.To, m.Subject, m.Text)
	return nil
}
