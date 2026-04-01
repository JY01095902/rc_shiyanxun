package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/JY01095902/rc_shiyanxun/api"
	"github.com/JY01095902/rc_shiyanxun/infra"
	"github.com/JY01095902/rc_shiyanxun/usecase"
	"github.com/gofiber/fiber/v3"
)

func main() {
	ctx := context.Background()
	repo := infra.NewMemoryNotificationRepository()

	uc := usecase.NewNotificationUseCase(
		repo,
		&http.Client{Timeout: 10 * time.Second},
		usecase.LogAlerter{},
	)

	if err := uc.RecoverPending(ctx); err != nil {
		slog.Error("failed to recover pending notifications", "error", err)
	}

	app := fiber.New()
	api.NewHandler(uc).Register(app)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		if err := app.Listen(":8080"); err != nil {
			slog.Error("server error", "error", err)
		}
	}()

	<-quit
	slog.Info("shutting down")
	_ = app.Shutdown()
}
