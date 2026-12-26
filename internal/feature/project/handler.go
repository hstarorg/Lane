package project

import (
	"log/slog"
	"net/http"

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
	prot.PATCH("/:name", handleUpdate(svc))
	prot.POST("/:name/actions/:action", handleAction(svc))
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
