package errorreport

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Sentry's SDK for Go adds the computer's name and more on its own, so the event is written here:
// https://develop.sentry.dev/sdk/foundations/envelopes/event-payloads/
type event struct {
	EventID     string            `json:"event_id"`
	Timestamp   string            `json:"timestamp"`
	Platform    string            `json:"platform"`
	Level       string            `json:"level"`
	Release     string            `json:"release"`
	Environment string            `json:"environment,omitempty"`
	Tags        map[string]string `json:"tags"`
	User        *user             `json:"user,omitempty"`
	Fingerprint []string          `json:"fingerprint"`
	Exception   exceptions        `json:"exception"`
	SDK         sdk               `json:"sdk"`
}

type user struct {
	ID string `json:"id"`
}

type exceptions struct {
	Values []exception `json:"values"`
}

type exception struct {
	Type       string      `json:"type"`
	Value      string      `json:"value"`
	Stacktrace *stacktrace `json:"stacktrace,omitempty"`
}

type stacktrace struct {
	Frames []frame `json:"frames"` // oldest first
}

type frame struct {
	Function string `json:"function"`
	Filename string `json:"filename"`
	Line     int    `json:"lineno"`
	InApp    bool   `json:"in_app"`
}

type sdk struct {
	Name     string            `json:"name"`
	Version  string            `json:"version"`
	Settings map[string]string `json:"settings"`
}

const (
	sdkName    = "shade.go"
	sdkVersion = "1.0.0"
)

func (r *Reporter) event(id string, now time.Time, f failure) event {
	e := event{
		EventID: id, Timestamp: now.UTC().Format(time.RFC3339), Platform: "go", Level: "error",
		Release: "shade@" + strings.TrimPrefix(r.opts.Release, "v"), Environment: r.opts.Environment,
		Tags: map[string]string{
			"code": string(f.code), "step": f.step, "cause": f.cause, "process": r.opts.Process,
			"os": runtime.GOOS, "arch": runtime.GOARCH,
		},
		Fingerprint: f.fingerprint(),
		Exception:   exceptions{Values: []exception{{Type: string(f.code), Value: strings.Trim(f.step+": "+f.cause, ": ")}}},
		SDK:         sdk{Name: sdkName, Version: sdkVersion, Settings: map[string]string{"infer_ip": "never"}},
	}
	for name, value := range e.Tags {
		if value == "" {
			delete(e.Tags, name)
		}
	}
	if f.fatal {
		e.Level = "fatal"
	}
	if r.account != "" {
		e.User = &user{ID: r.account}
	}
	if len(f.frames) > 0 {
		frames := slices.Clone(f.frames)
		slices.Reverse(frames)
		e.Exception.Values[0].Stacktrace = &stacktrace{Frames: frames}
	}
	return e
}

type endpoint struct{ url, key string }

// parseDSN reads scheme://key@host/path/project.
func parseDSN(dsn string) (endpoint, bool) {
	u, err := url.Parse(dsn)
	if err != nil || u.Host == "" || u.User.Username() == "" {
		return endpoint{}, false
	}
	path, project, ok := cutLast(u.Path, "/")
	if !ok || project == "" {
		return endpoint{}, false
	}
	return endpoint{url: fmt.Sprintf("%s://%s%s/api/%s/envelope/", u.Scheme, u.Host, path, project), key: u.User.Username()}, true
}

func cutLast(s, sep string) (before, after string, found bool) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+len(sep):], true
}

// answers says Sentry can be reached, whatever it answers.
func (to endpoint) answers(client *http.Client) bool {
	res, err := client.Head(to.url)
	if err != nil {
		return false
	}
	_ = res.Body.Close()
	return true
}

// send says whether the report is over with, delivered or refused, or how long to wait before the
// next try.
func (to endpoint) send(ctx context.Context, client *http.Client, data []byte, now time.Time) (done bool, wait time.Duration) {
	var id struct {
		EventID string `json:"event_id"`
	}
	if json.Unmarshal(data, &id) != nil || id.EventID == "" {
		return true, 0
	}
	var body bytes.Buffer
	fmt.Fprintf(&body, "{\"event_id\":%q,\"sent_at\":%q}\n", id.EventID, now.UTC().Format(time.RFC3339))
	fmt.Fprintf(&body, "{\"type\":\"event\",\"length\":%d}\n", len(data))
	body.Write(data)
	body.WriteByte('\n')

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, to.url, &body)
	if err != nil {
		return true, 0
	}
	req.Header.Set("Content-Type", "application/x-sentry-envelope")
	req.Header.Set("User-Agent", sdkName+"/"+sdkVersion)
	req.Header.Set("X-Sentry-Auth", fmt.Sprintf("Sentry sentry_version=7, sentry_client=%s/%s, sentry_key=%s", sdkName, sdkVersion, to.key))
	res, err := client.Do(req)
	if err != nil {
		return false, 0
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	switch {
	case res.StatusCode == http.StatusTooManyRequests:
		seconds, err := strconv.Atoi(res.Header.Get("Retry-After"))
		if err != nil || seconds <= 0 {
			seconds = 60
		}
		return false, time.Duration(seconds) * time.Second
	case res.StatusCode >= 500:
		return false, 0
	}
	return true, 0
}
