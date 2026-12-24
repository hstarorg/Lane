package server

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/uptrace/bun"
)

func New(database *bun.DB, uiFS fs.FS, version string) *echo.Echo {
	e := echo.NewWithConfig(echo.Config{
		Logger: slog.Default(),
	})

	e.Use(middleware.Recover())
	e.Use(middleware.RequestLogger())
	e.Use(middleware.BodyLimit(4 << 20))

	e.GET("/healthz", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})
	e.GET("/readyz", func(c *echo.Context) error {
		if err := database.PingContext(c.Request().Context()); err != nil {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ready"})
	})

	api := e.Group("/api/v1")
	api.GET("/info", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{
			"name":    "lane",
			"version": version,
		})
	})

	registerSPA(e, uiFS)
	return e
}

func Start(ctx context.Context, e *echo.Echo, addr string) error {
	sc := echo.StartConfig{
		Address:         addr,
		HideBanner:      true,
		GracefulTimeout: 10 * time.Second,
		BeforeServeFunc: func(s *http.Server) error {
			s.ReadHeaderTimeout = 10 * time.Second
			// Do not set a short global WriteTimeout: it would terminate long-lived SSE/WebSocket streams.
			return nil
		},
	}
	if err := sc.Start(ctx, e); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
