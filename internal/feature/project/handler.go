package project

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/hstarorg/lane/internal/errs"
	"github.com/hstarorg/lane/internal/feature/auth"
	"github.com/hstarorg/lane/internal/provider"
	"github.com/labstack/echo/v5"
)

func RegisterRoutes(api *echo.Group, svc *Service, authSvc *auth.Service) {
	prot := api.Group("/projects", auth.RequireAuth(authSvc))
	prot.GET("", handleList(svc))
	prot.POST("", handleCreate(svc))
	prot.GET("/:name", handleGet(svc))
	prot.GET("/:name/secrets", handleGetSecrets(svc))
	prot.PATCH("/:name", handleUpdate(svc))
	prot.POST("/:name/actions/:action", handleAction(svc))
	prot.GET("/:name/runtime", handleInspectRuntime(svc))
	prot.GET("/:name/logs/stream", handleStreamLogs(svc))
	prot.DELETE("/:name", handleDelete(svc))
}

func handleList(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		items, err := svc.List(c.Request().Context())
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"projects": items})
	}
}

func handleCreate(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req CreateInput
		if err := c.Bind(&req); err != nil {
			return errs.BadRequest("invalid JSON request body")
		}
		view, err := svc.Create(c.Request().Context(), req)
		if err != nil {
			return err
		}
		var targetID any
		if view.TargetID != nil {
			targetID = *view.TargetID
		}
		slog.Info("project created", "event", "project.created", "project", view.Name, "target_id", targetID)
		return c.JSON(http.StatusCreated, map[string]any{"project": view})
	}
}

func handleGet(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		view, err := svc.GetByName(c.Request().Context(), c.Param("name"))
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"project": view})
	}
}

func handleGetSecrets(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		name := c.Param("name")
		secrets, err := svc.GetSecrets(c.Request().Context(), name)
		if err != nil {
			return err
		}
		slog.Info("project secrets revealed", "event", "project.secrets_revealed", "project", name, "ip", c.RealIP())
		return c.JSON(http.StatusOK, map[string]any{"secrets": secrets})
	}
}

func handleUpdate(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req UpdateInput
		if err := c.Bind(&req); err != nil {
			return errs.BadRequest("invalid JSON request body")
		}
		view, err := svc.Update(c.Request().Context(), c.Param("name"), req)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"project": view})
	}
}

func handleAction(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		action := provider.RuntimeAction(c.Param("action"))
		view, err := svc.RunAction(c.Request().Context(), c.Param("name"), action)
		if err != nil {
			return err
		}
		slog.Info("project runtime action completed",
			"event", "project.action",
			"project", view.Name,
			"action", action,
			"state", view.State,
			"ip", c.RealIP(),
		)
		return c.JSON(http.StatusOK, map[string]any{"project": view})
	}
}

func handleDelete(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		name := c.Param("name")
		if err := svc.Delete(c.Request().Context(), name); err != nil {
			return err
		}
		slog.Info("project deleted", "event", "project.deleted", "project", name)
		return c.NoContent(http.StatusNoContent)
	}
}

func handleInspectRuntime(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		services, err := svc.InspectRuntime(c.Request().Context(), c.Param("name"))
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"services": services})
	}
}

func handleStreamLogs(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		name := c.Param("name")
		// Validate project exists before committing SSE headers.
		if _, err := svc.GetByName(c.Request().Context(), name); err != nil {
			return err
		}

		serviceName := c.QueryParam("service")
		tail, _ := strconv.Atoi(c.QueryParam("tail"))
		if tail <= 0 || tail > 2000 {
			tail = 200
		}

		res := c.Response()
		res.Header().Set("Content-Type", "text/event-stream")
		res.Header().Set("Cache-Control", "no-cache")
		res.Header().Set("Connection", "keep-alive")
		res.Header().Set("X-Accel-Buffering", "no")
		res.WriteHeader(http.StatusOK)

		rc := http.NewResponseController(res)
		writeSSE := func(eventName string, payload any) {
			data, err := json.Marshal(payload)
			if err != nil {
				return
			}
			_, _ = fmt.Fprintf(res, "event: %s\ndata: %s\n\n", eventName, data)
			_ = rc.Flush()
		}

		writeSSE("ready", map[string]string{"project": name, "service": serviceName})

		session := auth.CurrentSession(c)
		err := svc.StreamLogs(c.Request().Context(), session.ID, name, serviceName, tail, func(line string) {
			writeSSE("log", map[string]string{"line": line})
		})
		if err != nil {
			writeSSE("error", map[string]string{"message": err.Error()})
		}
		return nil
	}
}
