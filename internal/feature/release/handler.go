package release

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/errs"
	"github.com/hstarorg/lane/internal/feature/auth"
	"github.com/labstack/echo/v5"
)

type createReleaseRequest struct {
	Version string `json:"version"`
	Note    string `json:"note"`
}

func RegisterRoutes(api *echo.Group, svc *Service, authSvc *auth.Service) {
	prot := api.Group("", auth.RequireAuth(authSvc))
	prot.GET("/releases", handleListRecent(svc))
	prot.GET("/releases/:id", handleGet(svc))
	prot.POST("/releases/:id/cancel", handleCancel(svc))
	prot.GET("/releases/:id/stream", handleStream(svc))

	prot.GET("/projects/:name/releases", handleListByProject(svc))
	prot.POST("/projects/:name/releases", handleCreate(svc))
}

func handleListRecent(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		limit, _ := strconv.Atoi(c.QueryParam("limit"))
		items, err := svc.ListRecent(c.Request().Context(), limit, c.QueryParam("summary") == "1")
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"releases": items})
	}
}

func handleListByProject(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		beforeSeq, _ := strconv.ParseInt(c.QueryParam("before_seq"), 10, 64)
		limit, _ := strconv.Atoi(c.QueryParam("limit"))
		items, err := svc.ListByProject(c.Request().Context(), c.Param("name"), beforeSeq, limit, c.QueryParam("summary") == "1")
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"releases": items})
	}
}

func handleCreate(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req createReleaseRequest
		if err := c.Bind(&req); err != nil {
			return errs.BadRequest("invalid JSON request body")
		}
		view, err := svc.Create(c.Request().Context(), c.Param("name"), req.Version, req.Note)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, map[string]any{"release": view})
	}
}

func handleGet(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		id, err := parseID(c.Param("id"))
		if err != nil {
			return err
		}
		view, err := svc.GetByID(c.Request().Context(), id)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"release": view})
	}
}

func handleCancel(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		id, err := parseID(c.Param("id"))
		if err != nil {
			return err
		}
		if err := svc.Cancel(c.Request().Context(), id); err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	}
}

func handleStream(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		id, err := parseID(c.Param("id"))
		if err != nil {
			return err
		}
		session := auth.CurrentSession(c)
		ch, cancel := svc.Stream().Subscribe(id, session.ID)
		defer cancel()

		view, err := svc.GetByID(c.Request().Context(), id)
		if err != nil {
			return err
		}

		res := c.Response()
		res.Header().Set("Content-Type", "text/event-stream")
		res.Header().Set("Cache-Control", "no-cache")
		res.Header().Set("Connection", "keep-alive")
		res.Header().Set("X-Accel-Buffering", "no")
		res.WriteHeader(http.StatusOK)

		rc := http.NewResponseController(res)
		writeSSE := func(eventName string, payload any) error {
			data, err := json.Marshal(payload)
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintf(res, "event: %s\ndata: %s\n\n", eventName, data); err != nil {
				return err
			}
			return rc.Flush()
		}

		if err := writeSSE("snapshot", view); err != nil {
			return nil
		}
		if view.Status != db.ReleaseStatusPending && view.Status != db.ReleaseStatusRunning {
			return nil
		}

		for {
			select {
			case <-c.Request().Context().Done():
				return nil
			case ev, ok := <-ch:
				if !ok {
					return nil
				}
				if err := writeSSE(ev.Type, ev); err != nil {
					return nil
				}
			}
		}
	}
}

func parseID(raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errs.BadRequest("invalid release id")
	}
	return id, nil
}
