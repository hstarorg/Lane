package auth

import (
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
			svc.TouchSession(c.Request().Context(), session, extractSessionMeta(c, time.Now().UTC()))
			c.Set(ctxKeySession, session)
			c.Set(ctxKeyUser, user)
			return next(c)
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
