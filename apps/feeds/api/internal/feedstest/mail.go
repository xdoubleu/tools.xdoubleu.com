package feedstest

import (
	"context"
	"errors"
	"sync"
)

// Sent is a mail that Feeds had sent.
type Sent struct{ UserID, Subject, Text string }

// Mail keeps the mails of a test. The zero value is ready.
type Mail struct {
	mu   sync.Mutex
	sent []Sent
	errs map[string]error
}

// ErrMail is why a mail wasn't sent, when a test wants that.
var ErrMail = errors.New("the mail wasn't sent")

// Mail keeps a mail, unless the test wants it to fail.
func (m *Mail) Mail(_ context.Context, userID, subject, text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.errs[userID]; err != nil {
		return err
	}
	m.sent = append(m.sent, Sent{UserID: userID, Subject: subject, Text: text})
	return nil
}

// Fail lets every mail to userID fail with err; nil makes it work again.
func (m *Mail) Fail(userID string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.errs == nil {
		m.errs = map[string]error{}
	}
	m.errs[userID] = err
}

// To returns the mails to userID.
func (m *Mail) To(userID string) []Sent {
	m.mu.Lock()
	defer m.mu.Unlock()
	var to []Sent
	for _, sent := range m.sent {
		if sent.UserID == userID {
			to = append(to, sent)
		}
	}
	return to
}
