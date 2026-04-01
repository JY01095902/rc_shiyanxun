package domain

import (
	"context"
)

// NotificationRepository is the persistence interface.
// Implementations live in the infrastructure layer.
type NotificationRepository interface {
	Save(ctx context.Context, n *Notification) error
	FindByID(ctx context.Context, id string) (*Notification, error)

	// FindForRecovery returns all notifications with status=pending or delivering.
	// Used on startup to recover in-flight notifications after a crash.
	// delivering records may exist if the process crashed after MarkDelivering but before MarkDone/MarkFailed.
	FindForRecovery(ctx context.Context) ([]*Notification, error)

	Update(ctx context.Context, n *Notification) error
}
