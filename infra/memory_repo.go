package infra

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/JY01095902/rc_shiyanxun/domain"
)

type MemoryNotificationRepository struct {
	mu    sync.RWMutex
	store map[string]*domain.Notification
}

func NewMemoryNotificationRepository() *MemoryNotificationRepository {
	return &MemoryNotificationRepository{store: make(map[string]*domain.Notification)}
}

func copyNotification(n *domain.Notification) *domain.Notification {
	cp := *n
	if n.Payload != nil {
		cp.Payload = make(json.RawMessage, len(n.Payload))
		copy(cp.Payload, n.Payload)
	}
	return &cp
}

func (r *MemoryNotificationRepository) Save(_ context.Context, n *domain.Notification) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.store[n.ID] = copyNotification(n)
	return nil
}

func (r *MemoryNotificationRepository) FindByID(_ context.Context, id string) (*domain.Notification, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	n, ok := r.store[id]
	if !ok {
		return nil, nil
	}
	return copyNotification(n), nil
}

func (r *MemoryNotificationRepository) FindForRecovery(_ context.Context) ([]*domain.Notification, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var result []*domain.Notification
	for _, n := range r.store {
		if n.Status == domain.StatusPending || n.Status == domain.StatusDelivering {
			result = append(result, copyNotification(n))
		}
	}
	return result, nil
}

func (r *MemoryNotificationRepository) Update(_ context.Context, n *domain.Notification) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.store[n.ID]; !ok {
		return fmt.Errorf("notification %s not found", n.ID)
	}
	r.store[n.ID] = copyNotification(n)
	return nil
}
