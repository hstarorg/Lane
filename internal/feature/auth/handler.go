package auth

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/errs"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

type credentialsRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type userResponse struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

type statusResponse struct {
	Initialized   bool          `json:"initialized"`
	Authenticated bool          `json:"authenticated"`
	User          *userResponse `json:"user"`
}

type authResponse struct {
	User userResponse `json:"user"`
}

type meResponse struct {
	User      userResponse `json:"user"`
	SessionID int64        `json:"session_id"`
}

type sessionItemResponse struct {
	ID         int64     `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	IsCurrent  bool      `json:"is_current"`
	Device     string    `json:"device"`
	DeviceType string    `json:"device_type"`
	OS         string    `json:"os"`
	Browser    string    `json:"browser"`
	IP         string    `json:"ip"`
	Location   string    `json:"location"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func authRateLimiter() echo.MiddlewareFunc {
	return middleware.RateLimiterWithConfig(middleware.RateLimiterConfig{
		Store: middleware.NewRateLimiterMemoryStoreWithConfig(middleware.RateLimiterMemoryStoreConfig{
			Rate:      5.0 / 60.0, // 5 req/min sustained per IP
			Burst:     10,
			ExpiresIn: 10 * time.Minute,
		}),
		IdentifierExtractor: func(c *echo.Context) (string, error) {
			return c.RealIP(), nil
		},
		DenyHandler: func(c *echo.Context, _ string, _ error) error {
			c.Response().Header().Set("Retry-After", "12")
			return errs.TooManyRequests("too many authentication attempts, please try again later")
		},
	})
}

func RegisterRoutes(api *echo.Group, svc *Service) {
	rateLimit := authRateLimiter()
	pub := api.Group("/auth")
	pub.GET("/status", handleStatus(svc))
	pub.POST("/setup", handleSetup(svc), rateLimit)
	pub.POST("/login", handleLogin(svc), rateLimit)
	pub.POST("/logout", handleLogout(svc))

	prot := api.Group("/auth", RequireAuth(svc))
	prot.GET("/me", handleMe())
	prot.GET("/sessions", handleListSessions(svc))
	prot.DELETE("/sessions", handleRevokeOtherSessions(svc))
	prot.DELETE("/sessions/:id", handleRevokeSession(svc))
	prot.POST("/password", handleChangePassword(svc), rateLimit)
}

func handleStatus(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		initialized, err := svc.Initialized(c.Request().Context())
		if err != nil {
			return err
		}
		resp := statusResponse{Initialized: initialized}
		if initialized {
			if cookie, err := c.Cookie(SessionCookieName); err == nil && cookie.Value != "" {
				if _, user, err := svc.Authenticate(c.Request().Context(), cookie.Value); err == nil {
					resp.Authenticated = true
					resp.User = toUserResponse(user)
				}
			}
		}
		return c.JSON(http.StatusOK, resp)
	}
}

func handleSetup(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req credentialsRequest
		if err := c.Bind(&req); err != nil {
			return errs.BadRequest("invalid JSON request body")
		}
		user, session, token, err := svc.Setup(
			c.Request().Context(),
			req.Username,
			req.Password,
			extractSessionMeta(c, time.Now().UTC()),
		)
		if err != nil {
			return err
		}
		setSessionCookie(c, token, session.ExpiresAt)
		slog.Info("owner account initialized",
			"event", "auth.setup",
			"user_id", user.ID,
			"username", user.Username,
			"session_id", session.ID,
			"ip", c.RealIP(),
			"ua", c.Request().UserAgent(),
		)
		return c.JSON(http.StatusCreated, authResponse{User: *toUserResponse(user)})
	}
}

func handleLogin(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req credentialsRequest
		if err := c.Bind(&req); err != nil {
			return errs.BadRequest("invalid JSON request body")
		}
		var prevToken string
		if cookie, err := c.Cookie(SessionCookieName); err == nil {
			prevToken = cookie.Value
		}
		user, session, token, err := svc.Login(
			c.Request().Context(),
			req.Username,
			req.Password,
			prevToken,
			extractSessionMeta(c, time.Now().UTC()),
		)
		if err != nil {
			slog.Warn("login failed",
				"event", "auth.login_failed",
				"username", truncateLogField(req.Username, 64),
				"ip", c.RealIP(),
				"ua", truncateLogField(c.Request().UserAgent(), 256),
			)
			return err
		}
		setSessionCookie(c, token, session.ExpiresAt)
		slog.Info("user logged in",
			"event", "auth.login",
			"user_id", user.ID,
			"username", user.Username,
			"session_id", session.ID,
			"ip", c.RealIP(),
			"ua", c.Request().UserAgent(),
		)
		return c.JSON(http.StatusOK, authResponse{User: *toUserResponse(user)})
	}
}

func handleLogout(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if cookie, err := c.Cookie(SessionCookieName); err == nil && cookie.Value != "" {
			if err := svc.Logout(c.Request().Context(), cookie.Value); err != nil {
				return err
			}
			slog.Info("user logged out",
				"event", "auth.logout",
				"ip", c.RealIP(),
				"ua", c.Request().UserAgent(),
			)
		}
		clearSessionCookie(c)
		return c.NoContent(http.StatusNoContent)
	}
}

func handleMe() echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		user := CurrentUser(c)
		session := CurrentSession(c)
		return c.JSON(http.StatusOK, meResponse{
			User:      *toUserResponse(user),
			SessionID: session.ID,
		})
	}
}

func handleListSessions(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		user := CurrentUser(c)
		current := CurrentSession(c)
		sessions, err := svc.ListSessions(c.Request().Context(), user.ID)
		if err != nil {
			return err
		}
		items := make([]sessionItemResponse, 0, len(sessions))
		for _, s := range sessions {
			meta := sessionMetaFromData(s.Data, s.CreatedAt)
			items = append(items, sessionItemResponse{
				ID:         s.ID,
				CreatedAt:  s.CreatedAt,
				LastSeenAt: meta.LastSeenAt,
				ExpiresAt:  s.ExpiresAt,
				IsCurrent:  s.ID == current.ID,
				Device:     meta.Device,
				DeviceType: meta.DeviceType,
				OS:         meta.OS,
				Browser:    meta.Browser,
				IP:         meta.IP,
				Location:   meta.Location,
			})
		}
		return c.JSON(http.StatusOK, map[string]any{"sessions": items})
	}
}

func handleRevokeSession(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return errs.BadRequest("invalid session id")
		}
		user := CurrentUser(c)
		current := CurrentSession(c)
		if err := svc.RevokeSession(c.Request().Context(), user.ID, id); err != nil {
			return err
		}
		if id == current.ID {
			clearSessionCookie(c)
		}
		slog.Info("session revoked",
			"event", "auth.session_revoked",
			"user_id", user.ID,
			"session_id", id,
			"ip", c.RealIP(),
		)
		return c.NoContent(http.StatusNoContent)
	}
}

func handleRevokeOtherSessions(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		user := CurrentUser(c)
		current := CurrentSession(c)
		revoked, err := svc.RevokeOtherSessions(c.Request().Context(), user.ID, current.ID)
		if err != nil {
			return err
		}
		slog.Info("other sessions revoked",
			"event", "auth.other_sessions_revoked",
			"user_id", user.ID,
			"kept_session_id", current.ID,
			"revoked_count", revoked,
			"ip", c.RealIP(),
		)
		return c.JSON(http.StatusOK, map[string]int64{"revoked": revoked})
	}
}

func handleChangePassword(svc *Service) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req changePasswordRequest
		if err := c.Bind(&req); err != nil {
			return errs.BadRequest("invalid JSON request body")
		}
		user := CurrentUser(c)
		if err := svc.ChangePassword(c.Request().Context(), user.ID, req.CurrentPassword, req.NewPassword); err != nil {
			return err
		}
		clearSessionCookie(c)
		slog.Info("password changed",
			"event", "auth.password_changed",
			"user_id", user.ID,
			"ip", c.RealIP(),
		)
		return c.NoContent(http.StatusNoContent)
	}
}

func toUserResponse(u *db.User) *userResponse {
	return &userResponse{ID: u.ID, Username: u.Username}
}

func setSessionCookie(c *echo.Context, token string, expiresAt time.Time) {
	c.SetCookie(&http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   max(0, int(time.Until(expiresAt).Seconds())),
		HttpOnly: true,
		Secure:   c.Scheme() == "https",
		SameSite: http.SameSiteLaxMode,
	})
}

func truncateLogField(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	return s[:maxBytes] + "..."
}

func clearSessionCookie(c *echo.Context) {
	c.SetCookie(&http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   c.Scheme() == "https",
		SameSite: http.SameSiteLaxMode,
	})
}
