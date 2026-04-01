package usecase

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/JY01095902/rc_shiyanxun/domain"
)

const (
	maxAttempts  = 5
	baseInterval = 10 * time.Second
)

type NotificationUseCase struct {
	repo    domain.NotificationRepository
	client  *http.Client
	alerter Alerter
}

func NewNotificationUseCase(
	repo domain.NotificationRepository,
	client *http.Client,
	alerter Alerter,
) *NotificationUseCase {
	return &NotificationUseCase{
		repo:    repo,
		client:  client,
		alerter: alerter,
	}
}

// Submit persists the notification and starts async delivery.
func (uc *NotificationUseCase) Submit(ctx context.Context, n *domain.Notification) error {
	if err := uc.repo.Save(ctx, n); err != nil {
		return fmt.Errorf("save notification: %w", err)
	}
	go uc.deliver(n)
	return nil
}

// GetByID returns a notification by ID for status querying.
func (uc *NotificationUseCase) GetByID(ctx context.Context, id string) (*domain.Notification, error) {
	return uc.repo.FindByID(ctx, id)
}

// Retry resets a dead notification to pending and restarts delivery.
func (uc *NotificationUseCase) Retry(ctx context.Context, id string) error {
	n, err := uc.repo.FindByID(ctx, id)
	if err != nil {
		return fmt.Errorf("find notification: %w", err)
	}
	if n == nil {
		return fmt.Errorf("notification not found")
	}
	if n.Status != domain.StatusDead {
		return fmt.Errorf("only dead notifications can be retried")
	}
	n.Status = domain.StatusPending
	n.AttemptCount = 0
	n.NextRetryAt = time.Now()
	if err := uc.repo.Update(ctx, n); err != nil {
		return fmt.Errorf("update notification: %w", err)
	}
	go uc.deliver(n)
	return nil
}

// RecoverPending is called on startup to resume delivery of in-flight notifications.
// It recovers both pending and delivering records — delivering may exist if the process
// crashed after MarkDelivering but before completion.
func (uc *NotificationUseCase) RecoverPending(ctx context.Context) error {
	notifications, err := uc.repo.FindForRecovery(ctx)
	if err != nil {
		return fmt.Errorf("find notifications for recovery: %w", err)
	}
	for _, n := range notifications {
		n.Status = domain.StatusPending
		go uc.deliver(n)
	}
	return nil
}

// deliver executes the HTTP request and retries with exponential backoff
// until the notification is done or dead.
func (uc *NotificationUseCase) deliver(n *domain.Notification) {
	ctx := context.Background()

	for {
		if delay := time.Until(n.NextRetryAt); delay > 0 {
			time.Sleep(delay)
		}

		n.MarkDelivering()
		if err := uc.repo.Update(ctx, n); err != nil {
			return
		}

		errMsg := uc.send(n)
		if errMsg == "" {
			n.MarkDone()
			_ = uc.repo.Update(ctx, n)
			return
		}

		n.MarkFailed(errMsg)
		if n.AttemptCount >= maxAttempts {
			n.MarkDead()
			_ = uc.repo.Update(ctx, n)
			uc.alerter.Alert(ctx, n.ID, n.LastError)
			return
		}

		n.NextRetryAt = time.Now().Add(baseInterval * (1 << (n.AttemptCount - 1)))
		n.Status = domain.StatusPending
		_ = uc.repo.Update(ctx, n)
	}
}

// send performs the actual HTTP POST to the vendor and returns a non-empty
// error string on failure.
func (uc *NotificationUseCase) send(n *domain.Notification) string {
	req, err := http.NewRequest(http.MethodPost, n.URL, bytes.NewReader(n.Payload))
	if err != nil {
		return fmt.Sprintf("build request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := uc.client.Do(req)
	if err != nil {
		return fmt.Sprintf("http request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Sprintf("vendor returned status %d", resp.StatusCode)
	}
	return ""
}
