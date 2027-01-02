package project

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/coder/websocket"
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
	prot.GET("/:name/exec", handleExec(svc))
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
		snap, err := svc.InspectRuntime(c.Request().Context(), c.Param("name"))
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, snap)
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
		var writeMu sync.Mutex
		streamClosed := false
		defer func() {
			writeMu.Lock()
			streamClosed = true
			writeMu.Unlock()
		}()
		writeSSE := func(eventName string, payload any) {
			data, err := json.Marshal(payload)
			if err != nil {
				return
			}
			writeMu.Lock()
			defer writeMu.Unlock()
			if streamClosed {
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

const execIdleTimeout = 15 * time.Minute

type execClientMsg struct {
	Type string `json:"type"` // "input" | "resize"
	Data string `json:"data,omitempty"`
	Cols uint16 `json:"cols,omitempty"`
	Rows uint16 `json:"rows,omitempty"`
}

func handleExec(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		name := c.Param("name")
		colsVal, _ := strconv.Atoi(c.QueryParam("cols"))
		rowsVal, _ := strconv.Atoi(c.QueryParam("rows"))
		cols, rows := provider.ClampExecSize(uint16(max(0, colsVal)), uint16(max(0, rowsVal)))

		in := ExecOpenInput{
			Service:   c.QueryParam("service"),
			Container: c.QueryParam("container"),
			Shell:     c.QueryParam("shell"),
			Cols:      cols,
			Rows:      rows,
		}
		// Reject invalid request parameters with HTTP 400 before upgrading to WebSocket.
		if _, err := provider.ValidateExecRequest(provider.ExecRequest{
			ProjectName: name,
			Service:     in.Service,
			Container:   in.Container,
			Shell:       in.Shell,
			Cols:        in.Cols,
			Rows:        in.Rows,
		}); err != nil {
			return errs.BadRequest(err.Error())
		}

		// Validate project exists before upgrading to WebSocket so unknown projects return 404 without allocating WS resources.
		if _, err := svc.GetByName(c.Request().Context(), name); err != nil {
			return err
		}

		// Upgrade first (enforces same-origin 403) so runtime/agent errors can be sent as readable WS frames.
		conn, err := websocket.Accept(c.Response(), c.Request(), nil)
		if err != nil {
			return nil
		}
		defer func() { _ = conn.CloseNow() }()
		conn.SetReadLimit(64 << 10)

		session := auth.CurrentSession(c)
		execSess, execCtx, cleanup, err := svc.OpenExec(c.Request().Context(), session.ID, name, in)
		if err != nil {
			msg, _ := json.Marshal(map[string]string{"type": "error", "message": err.Error()})
			writeCtx, cancelWrite := context.WithTimeout(c.Request().Context(), 2*time.Second)
			_ = conn.Write(writeCtx, websocket.MessageText, msg)
			cancelWrite()
			_ = conn.CloseNow()
			return nil
		}
		defer func() {
			_ = execSess.Close()
			cleanup()
		}()

		slog.Info("container exec session opened",
			"event", "project.exec_open",
			"project", name,
			"service", c.QueryParam("service"),
			"ip", c.RealIP(),
		)

		wsCtx, cancelWS := context.WithCancel(execCtx)
		defer cancelWS()

		idleTimer := time.NewTimer(execIdleTimeout)
		defer idleTimer.Stop()
		var idleMu sync.Mutex
		resetIdle := func() {
			idleMu.Lock()
			if !idleTimer.Stop() {
				select {
				case <-idleTimer.C:
				default:
				}
			}
			idleTimer.Reset(execIdleTimeout)
			idleMu.Unlock()
		}

		go func() {
			select {
			case <-idleTimer.C:
				// Avoid conn.Close close-handshake wait which can block indefinitely on malformed/stalled peers.
				cancelWS()
				_ = conn.CloseNow()
			case <-wsCtx.Done():
			}
		}()

		// PTY -> Browser (binary frames for raw terminal bytes).
		outDone := make(chan struct{})
		go func() {
			defer close(outDone)
			buf := make([]byte, 8192)
			for {
				n, rErr := execSess.Read(buf)
				if n > 0 {
					resetIdle()
					if wErr := conn.Write(wsCtx, websocket.MessageBinary, buf[:n]); wErr != nil {
						cancelWS()
						return
					}
				}
				if rErr != nil {
					if wsCtx.Err() == nil {
						writeCtx, cancelWrite := context.WithTimeout(wsCtx, 2*time.Second)
						if !errors.Is(rErr, io.EOF) {
							msg, _ := json.Marshal(map[string]string{"type": "error", "message": rErr.Error()})
							_ = conn.Write(writeCtx, websocket.MessageText, msg)
						} else {
							msg, _ := json.Marshal(map[string]string{"type": "exit"})
							_ = conn.Write(writeCtx, websocket.MessageText, msg)
						}
						cancelWrite()
					}
					cancelWS()
					_ = conn.CloseNow()
					return
				}
			}
		}()

		// Browser -> PTY (binary raw input or JSON text input/resize).
		for {
			msgType, data, rErr := conn.Read(wsCtx)
			if rErr != nil {
				cancelWS()
				break
			}
			resetIdle()
			if msgType == websocket.MessageBinary {
				if _, wErr := execSess.Write(data); wErr != nil {
					cancelWS()
					break
				}
				continue
			}
			var msg execClientMsg
			if err := json.Unmarshal(data, &msg); err != nil {
				continue
			}
			switch msg.Type {
			case "input":
				if msg.Data != "" {
					if _, wErr := execSess.Write([]byte(msg.Data)); wErr != nil {
						cancelWS()
						goto done
					}
				}
			case "resize":
				if msg.Cols > 0 && msg.Rows > 0 {
					_ = execSess.Resize(msg.Cols, msg.Rows)
				}
			}
		}

	done:
		_ = execSess.Close()
		<-outDone
		_ = execSess.Wait()
		return nil
	}
}
