// Package notifytest holds a notify.Sender for tests in any package: it
// records what it would have delivered instead of sending it.
//
// Only test code may import it; its guard test fails otherwise. It imports
// nothing from notify, so notify's own tests can use it too.
package notifytest

import (
	"context"
	"sync"
)

// SentMessage is one recorded delivery.
type SentMessage struct {
	URL   string
	Title string
	Body  string
}

// RecorderSender records sends instead of delivering them.
type RecorderSender struct {
	mu   sync.Mutex
	sent []SentMessage
	// Err, if set, is returned by every Send (to exercise failure paths).
	Err error
}

// NewRecorderSender constructs a RecorderSender.
func NewRecorderSender() *RecorderSender { return &RecorderSender{} }

// Send records the message and returns r.Err.
func (r *RecorderSender) Send(_ context.Context, url, title, body string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, SentMessage{URL: url, Title: title, Body: body})
	return r.Err
}

// Sent returns a copy of recorded messages.
func (r *RecorderSender) Sent() []SentMessage {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]SentMessage, len(r.sent))
	copy(out, r.sent)
	return out
}
