package target

import (
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/errs"
	"github.com/hstarorg/lane/internal/feature/auth"
	"github.com/hstarorg/lane/internal/provider"
	"github.com/labstack/echo/v5"
)

type createTargetRequest struct {
	Name       string        `json:"name"`
	TargetType db.TargetType `json:"target_type"`
	ServerURL  string        `json:"server_url"`
}

type renameTargetRequest struct {
	Name string `json:"name"`
}

type resetTokenRequest struct {
	ServerURL string `json:"server_url"`
}

type targetTokenResponse struct {
	Target TargetView `json:"target"`
	Token  string     `json:"token"`
}

type pollRequest struct {
	InstanceID        string              `json:"instance_id"`
	ProtocolVersion   int                 `json:"protocol_version"`
	SupportedCommands []string            `json:"supported_commands"`
	Capabilities      []db.TargetType     `json:"capabilities"`
	AgentInfo         *db.TargetAgentInfo `json:"agent_info"`
	TimeoutMS         int                 `json:"timeout_ms"`
}

type eventsRequest struct {
	Events []provider.AgentEvent `json:"events"`
}

type disconnectRequest struct {
	InstanceID string `json:"instance_id"`
}

func RegisterRoutes(api *echo.Group, svc *Service, authSvc *auth.Service) {
	prot := api.Group("/targets", auth.RequireAuth(authSvc))
	prot.GET("", handleList(svc))
	prot.POST("", handleCreate(svc))
	prot.GET("/:id/token", handleGetToken(svc))
	prot.PATCH("/:id", handleRename(svc))
	prot.POST("/:id/reset-token", handleResetToken(svc))
	prot.DELETE("/:id", handleDelete(svc))

	agent := api.Group("/agent")
	agent.POST("/poll", handleAgentPoll(svc))
	agent.POST("/events", handleAgentEvents(svc))
	agent.POST("/disconnect", handleAgentDisconnect(svc))
}

func handleList(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		items, err := svc.List(c.Request().Context())
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"targets": items})
	}
}

func handleCreate(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req createTargetRequest
		if err := c.Bind(&req); err != nil {
			return errs.BadRequest("invalid JSON request body")
		}
		serverURL := strings.TrimSpace(req.ServerURL)
		if serverURL == "" {
			serverURL = requestOrigin(c)
		}
		view, token, err := svc.Create(c.Request().Context(), req.Name, req.TargetType, serverURL)
		if err != nil {
			return err
		}
		slog.Info("target created", "event", "target.created", "target_id", view.ID, "name", view.Name, "type", view.TargetType)
		return c.JSON(http.StatusCreated, targetTokenResponse{Target: view, Token: token})
	}
}

func handleRename(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		id, err := parseID(c.Param("id"))
		if err != nil {
			return err
		}
		var req renameTargetRequest
		if err := c.Bind(&req); err != nil {
			return errs.BadRequest("invalid JSON request body")
		}
		view, err := svc.Rename(c.Request().Context(), id, req.Name)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"target": view})
	}
}

func handleGetToken(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		id, err := parseID(c.Param("id"))
		if err != nil {
			return err
		}
		view, token, err := svc.GetToken(c.Request().Context(), id, requestOrigin(c))
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, targetTokenResponse{Target: view, Token: token})
	}
}

func handleResetToken(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		id, err := parseID(c.Param("id"))
		if err != nil {
			return err
		}
		var req resetTokenRequest
		_ = c.Bind(&req)
		serverURL := strings.TrimSpace(req.ServerURL)
		if serverURL == "" {
			serverURL = requestOrigin(c)
		}
		view, token, err := svc.ResetToken(c.Request().Context(), id, serverURL)
		if err != nil {
			return err
		}
		slog.Info("target token reset", "event", "target.token_reset", "target_id", id)
		return c.JSON(http.StatusOK, targetTokenResponse{Target: view, Token: token})
	}
}

func handleDelete(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		id, err := parseID(c.Param("id"))
		if err != nil {
			return err
		}
		if err := svc.Delete(c.Request().Context(), id); err != nil {
			return err
		}
		slog.Info("target deleted", "event", "target.deleted", "target_id", id)
		return c.NoContent(http.StatusNoContent)
	}
}

func handleAgentPoll(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		secret := extractBearer(c.Request().Header.Get("Authorization"))
		t, err := svc.AuthenticateAgent(c.Request().Context(), secret)
		if err != nil {
			return err
		}
		var req pollRequest
		_ = c.Bind(&req)
		if req.Capabilities != nil && !slices.Contains(req.Capabilities, t.TargetType) {
			return errs.BadRequest(fmt.Sprintf("agent capability mismatch: target %q requires %s", t.Name, t.TargetType))
		}
		if err := svc.Hub().Claim(t.ID, strings.TrimSpace(req.InstanceID)); err != nil {
			return err
		}
		protoVer := req.ProtocolVersion
		supported := req.SupportedCommands
		if req.AgentInfo != nil {
			if protoVer == 0 {
				protoVer = req.AgentInfo.ProtocolVersion
			}
			if len(supported) == 0 {
				supported = req.AgentInfo.SupportedCommands
			}
			if req.AgentInfo.ProtocolVersion == 0 {
				req.AgentInfo.ProtocolVersion = protoVer
			}
			if len(req.AgentInfo.SupportedCommands) == 0 && len(supported) > 0 {
				req.AgentInfo.SupportedCommands = supported
			}
		}
		svc.Hub().SetAgentMeta(t.ID, protoVer, supported)
		if err := svc.TouchAgent(c.Request().Context(), t, req.AgentInfo); err != nil {
			return err
		}
		timeout := provider.DefaultPollTimeout
		if req.TimeoutMS > 0 && req.TimeoutMS <= 25_000 {
			timeout = time.Duration(req.TimeoutMS) * time.Millisecond
		}
		cmd, revoked := svc.Hub().Poll(c.Request().Context(), t.ID, timeout)
		if revoked {
			return errs.Unauthorized("agent session disconnected")
		}
		if cmd == nil {
			return c.NoContent(http.StatusNoContent)
		}
		return c.JSON(http.StatusOK, cmd)
	}
}

func handleAgentEvents(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		secret := extractBearer(c.Request().Header.Get("Authorization"))
		t, err := svc.AuthenticateAgent(c.Request().Context(), secret)
		if err != nil {
			return err
		}
		svc.Hub().TouchLease(t.ID)
		var req eventsRequest
		if err := c.Bind(&req); err != nil {
			return errs.BadRequest("invalid JSON request body")
		}
		canceled := false
		for _, ev := range req.Events {
			if svc.Hub().ReportEvent(t.ID, ev) {
				canceled = true
			}
		}
		return c.JSON(http.StatusOK, map[string]bool{"cancel": canceled})
	}
}

func handleAgentDisconnect(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		secret := extractBearer(c.Request().Header.Get("Authorization"))
		t, err := svc.AuthenticateAgent(c.Request().Context(), secret)
		if err != nil {
			return err
		}
		var req disconnectRequest
		_ = c.Bind(&req)
		svc.Hub().DisconnectInstance(t.ID, strings.TrimSpace(req.InstanceID))
		return c.NoContent(http.StatusNoContent)
	}
}

func parseID(raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errs.BadRequest("invalid id")
	}
	return id, nil
}

func extractBearer(header string) string {
	const prefix = "Bearer "
	if len(header) > len(prefix) && strings.EqualFold(header[:len(prefix)], prefix) {
		return strings.TrimSpace(header[len(prefix):])
	}
	return ""
}

func requestOrigin(c *echo.Context) string {
	return c.Scheme() + "://" + c.Request().Host
}
