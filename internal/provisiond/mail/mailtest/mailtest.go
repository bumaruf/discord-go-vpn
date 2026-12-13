// Package mailtest is a mail.Sender that keeps the messages for tests to read.
package mailtest

import (
	"context"
	"sync"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/mail"
)

type Outbox struct {
	mu   sync.Mutex
	sent []mail.Message
	Err  error // returned by Send when set
}

func (o *Outbox) Send(_ context.Context, m mail.Message) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.Err != nil {
		return o.Err
	}
	o.sent = append(o.sent, m)
	return nil
}

func (o *Outbox) Sent() []mail.Message {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]mail.Message(nil), o.sent...)
}

// Last returns the latest message, and false when none was sent.
func (o *Outbox) Last() (mail.Message, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.sent) == 0 {
		return mail.Message{}, false
	}
	return o.sent[len(o.sent)-1], true
}
