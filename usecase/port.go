package usecase

import "context"

type Alerter interface {
	Alert(ctx context.Context, notificationID string, lastError string)
}
