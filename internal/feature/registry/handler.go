package registry

import (
	"net/http"
	"strconv"

	"github.com/hstarorg/lane/internal/errs"
	"github.com/hstarorg/lane/internal/feature/auth"
	"github.com/labstack/echo/v5"
)

type createRequest struct {
	Server     string `json:"server"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	IsInsecure bool   `json:"is_insecure"`
}

type updateRequest struct {
	Server     *string `json:"server"`
	Username   *string `json:"username"`
	Password   *string `json:"password"`
	IsInsecure *bool   `json:"is_insecure"`
}

type testRequest struct {
	ID         *int64 `json:"id"`
	Server     string `json:"server"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	IsInsecure *bool  `json:"is_insecure"`
}

func RegisterRoutes(api *echo.Group, svc *Service, authSvc *auth.Service) {
	prot := api.Group("/registries", auth.RequireAuth(authSvc))
	prot.GET("", handleList(svc))
	prot.POST("", handleCreate(svc))
	prot.POST("/test", handleTest(svc))
	prot.PATCH("/:id", handleUpdate(svc))
	prot.DELETE("/:id", handleDelete(svc))
}

func handleList(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		items, err := svc.List(c.Request().Context())
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"registries": items})
	}
}

func handleCreate(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req createRequest
		if err := c.Bind(&req); err != nil {
			return errs.BadRequest("invalid request body")
		}
		item, err := svc.Create(c.Request().Context(), CreateInput{
			Server:     req.Server,
			Username:   req.Username,
			Password:   req.Password,
			IsInsecure: req.IsInsecure,
		})
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, map[string]any{"registry": item})
	}
}

func handleTest(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		var req testRequest
		if err := c.Bind(&req); err != nil {
			return errs.BadRequest("invalid request body")
		}
		res, err := svc.Test(c.Request().Context(), TestInput{
			ID:         req.ID,
			Server:     req.Server,
			Username:   req.Username,
			Password:   req.Password,
			IsInsecure: req.IsInsecure,
		})
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, res)
	}
}

func handleUpdate(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return errs.BadRequest("invalid registry id")
		}
		var req updateRequest
		if err := c.Bind(&req); err != nil {
			return errs.BadRequest("invalid request body")
		}
		item, err := svc.Update(c.Request().Context(), id, UpdateInput{
			Server:     req.Server,
			Username:   req.Username,
			Password:   req.Password,
			IsInsecure: req.IsInsecure,
		})
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"registry": item})
	}
}

func handleDelete(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return errs.BadRequest("invalid registry id")
		}
		if err := svc.Delete(c.Request().Context(), id); err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	}
}
