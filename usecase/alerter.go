package usecase

import (
	"context"
	"log/slog"
)

type LogAlerter struct{}

func (LogAlerter) Alert(_ context.Context, notificationID string, lastError string) {
	slog.Error("notification dead, manual intervention required",
		"notification_id", notificationID,
		"last_error", lastError,
	)
}
