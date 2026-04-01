package api

import (
	"encoding/json"
	"time"

	"github.com/JY01095902/rc_shiyanxun/domain"
	"github.com/JY01095902/rc_shiyanxun/usecase"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

type Handler struct {
	uc *usecase.NotificationUseCase
}

func NewHandler(uc *usecase.NotificationUseCase) *Handler {
	return &Handler{uc: uc}
}

func (h *Handler) Register(app *fiber.App) {
	app.Post("/notifications", h.submit)
	app.Get("/notifications/:id", h.get)
	app.Post("/notifications/:id/retry", h.retry)
}

type submitRequest struct {
	URL     string          `json:"url"`
	Payload json.RawMessage `json:"payload"`
}

type submitResponse struct {
	ID string `json:"id"`
}

func (h *Handler) submit(c fiber.Ctx) error {
	var req submitRequest
	if err := c.Bind().JSON(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	if req.URL == "" {
		return fiber.NewError(fiber.StatusBadRequest, "url is required")
	}
	if len(req.Payload) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "payload is required")
	}

	n := domain.NewNotification(uuid.NewString(), req.URL, req.Payload)
	if err := h.uc.Submit(c.Context(), n); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to submit notification")
	}

	return c.Status(fiber.StatusAccepted).JSON(submitResponse{ID: n.ID})
}

type notificationResponse struct {
	ID           string    `json:"id"`
	URL          string    `json:"url"`
	Status       string    `json:"status"`
	AttemptCount int       `json:"attempt_count"`
	LastError    string    `json:"last_error,omitempty"`
	NextRetryAt  *time.Time `json:"next_retry_at,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

func (h *Handler) retry(c fiber.Ctx) error {
	id := c.Params("id")
	if err := h.uc.Retry(c.Context(), id); err != nil {
		if err.Error() == "only dead notifications can be retried" {
			return fiber.NewError(fiber.StatusConflict, err.Error())
		}
		if err.Error() == "notification not found" {
			return fiber.NewError(fiber.StatusNotFound, err.Error())
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to retry notification")
	}
	return c.SendStatus(fiber.StatusAccepted)
}

func (h *Handler) get(c fiber.Ctx) error {
	id := c.Params("id")
	n, err := h.uc.GetByID(c.Context(), id)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to get notification")
	}
	if n == nil {
		return fiber.NewError(fiber.StatusNotFound, "notification not found")
	}

	resp := notificationResponse{
		ID:           n.ID,
		URL:          n.URL,
		Status:       string(n.Status),
		AttemptCount: n.AttemptCount,
		LastError:    n.LastError,
		CreatedAt:    n.CreatedAt,
	}
	if n.Status == domain.StatusPending || n.Status == domain.StatusDelivering {
		resp.NextRetryAt = &n.NextRetryAt
	}
	return c.JSON(resp)
}
