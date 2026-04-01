package domain

import (
	"encoding/json"
	"time"
)


type Status string

const (
	StatusPending    Status = "pending"
	StatusDelivering Status = "delivering"
	StatusDone       Status = "done"
	StatusDead       Status = "dead"
)

type Notification struct {
	ID           string
	URL          string
	Payload      json.RawMessage
	Status       Status
	AttemptCount int
	NextRetryAt  time.Time
	LastError    string
	CreatedAt    time.Time
}

func NewNotification(id, url string, payload json.RawMessage) *Notification {
	now := time.Now()
	return &Notification{
		ID:          id,
		URL:         url,
		Payload:     payload,
		Status:      StatusPending,
		NextRetryAt: now,
		CreatedAt:   now,
	}
}

func (n *Notification) MarkDelivering() {
	n.Status = StatusDelivering
}

func (n *Notification) MarkDone() {
	n.Status = StatusDone
}

func (n *Notification) MarkFailed(err string) {
	n.AttemptCount++
	n.LastError = err
}

func (n *Notification) MarkDead() {
	n.Status = StatusDead
}
