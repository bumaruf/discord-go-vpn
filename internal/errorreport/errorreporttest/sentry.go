// Package errorreporttest is the fake Sentry the tests send error reports to.
package errorreporttest

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"
)

// Sentry takes envelopes as Sentry's ingestion does: a header line, an item header line and the
// event's line.
type Sentry struct {
	*httptest.Server

	mu       sync.Mutex
	received []Received
	status   int
	header   http.Header
	requests int
	receive  func()
}

// Received is one event, decoded, and the whole request it came in.
type Received struct {
	Event Event
	Raw   string
	Auth  string
}

type Event struct {
	EventID     string            `json:"event_id"`
	Level       string            `json:"level"`
	Release     string            `json:"release"`
	Environment string            `json:"environment"`
	ServerName  string            `json:"server_name"`
	Tags        map[string]string `json:"tags"`
	User        map[string]string `json:"user"`
	SDK         struct {
		Settings map[string]string `json:"settings"`
	} `json:"sdk"`
	Exception struct {
		Values []struct {
			Type       string `json:"type"`
			Value      string `json:"value"`
			Stacktrace struct {
				Frames []struct {
					Function string `json:"function"`
					Filename string `json:"filename"`
					Line     int    `json:"lineno"`
				} `json:"frames"`
			} `json:"stacktrace"`
		} `json:"values"`
	} `json:"exception"`
}

func New() *Sentry {
	s := &Sentry{status: http.StatusOK}
	s.Server = httptest.NewServer(http.HandlerFunc(s.take))
	return s
}

// DSN is where a Reporter sends to reach this Sentry.
func (s *Sentry) DSN() string {
	return strings.Replace(s.URL, "://", "://public@", 1) + "/7"
}

// Answer has the next requests get status and header; only a 200 takes the event.
func (s *Sentry) Answer(status int, header http.Header) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.header = status, header
}

// OnReceive calls fn at each event taken.
func (s *Sentry) OnReceive(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.receive = fn
}

// Requests counts everything that reached it, events or not.
func (s *Sentry) Requests() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests
}

func (s *Sentry) Received() []Received {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Received(nil), s.received...)
}

// Wait returns the events with code once n of them arrived, or what there is after timeout.
func (s *Sentry) Wait(code string, n int, timeout time.Duration) []Received {
	deadline := time.Now().Add(timeout)
	for {
		var got []Received
		for _, r := range s.Received() {
			if r.Event.Tags["code"] == code {
				got = append(got, r)
			}
		}
		if len(got) >= n || time.Now().After(deadline) {
			return got
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (s *Sentry) take(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests++
	lines := bytes.Split(bytes.TrimSuffix(body, []byte("\n")), []byte("\n"))
	var event Event
	if r.URL.Path != "/api/7/envelope/" || len(lines) != 3 || json.Unmarshal(lines[2], &event) != nil {
		http.Error(w, "bad envelope", http.StatusBadRequest)
		return
	}
	for name, values := range s.header {
		w.Header()[name] = values
	}
	w.WriteHeader(s.status)
	if s.status != http.StatusOK {
		return
	}
	var head bytes.Buffer
	_ = r.Header.Write(&head)
	s.received = append(s.received, Received{Event: event, Raw: head.String() + string(body), Auth: r.Header.Get("X-Sentry-Auth")})
	if s.receive != nil {
		s.receive()
	}
}
