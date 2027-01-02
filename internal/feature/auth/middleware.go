package auth

import (
	"context"
	"errors"
	"time"

	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/errs"
	"github.com/labstack/echo/v5"
)

const (
	SessionCookieName = "lane_session"
	ctxKeyUser        = "auth_user"
	ctxKeySession     = "auth_session"
)

func RequireAuth(svc *Service) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			cookie, err := c.Cookie(SessionCookieName)
			if err != nil || cookie.Value == "" {
				return errs.Unauthorized("authentication required")
			}
			session, user, err := svc.Authenticate(c.Request().Context(), cookie.Value)
			if err != nil {
				return err
			}
			// Bind both explicit revocation and natural session expiry to the request context so
			// long-lived SSE / WebSocket streams terminate automatically when a session expires or is kicked.
			reqCtx, cancel := context.WithDeadline(c.Request().Context(), session.ExpiresAt)
			untrack, ok := svc.TrackRequest(session.TokenHash, cancel)
			if !ok {
				cancel()
				return errs.Unauthorized("session is invalid or expired")
			}
			defer func() {
				untrack()
				cancel()
			}()
			c.SetRequest(c.Request().WithContext(reqCtx))

			svc.TouchSession(reqCtx, session, extractSessionMeta(c, time.Now().UTC()))
			c.Set(ctxKeySession, session)
			c.Set(ctxKeyUser, user)
			err = next(c)
			if err != nil && errors.Is(err, context.Canceled) && svc.IsSessionRevoked(session.TokenHash) {
				return errs.Unauthorized("session is invalid or expired")
			}
			return err
		}
	}
}

func CurrentUser(c *echo.Context) *db.User {
	u, _ := c.Get(ctxKeyUser).(*db.User)
	return u
}

func CurrentSession(c *echo.Context) *db.Session {
	s, _ := c.Get(ctxKeySession).(*db.Session)
	return s
}
