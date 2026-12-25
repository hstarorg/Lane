package auth

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/errs"
	"github.com/labstack/echo/v5"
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

func RegisterRoutes(api *echo.Group, svc *Service) {
	pub := api.Group("/auth")
	pub.GET("/status", handleStatus(svc))
	pub.POST("/setup", handleSetup(svc))
	pub.POST("/login", handleLogin(svc))
	pub.POST("/logout", handleLogout(svc))

	prot := api.Group("/auth", RequireAuth(svc))
	prot.GET("/me", handleMe())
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
		user, session, token, err := svc.Setup(c.Request().Context(), req.Username, req.Password)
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
		user, session, token, err := svc.Login(c.Request().Context(), req.Username, req.Password, prevToken)
		if err != nil {
			slog.Warn("login failed",
				"event", "auth.login_failed",
				"username", req.Username,
				"ip", c.RealIP(),
				"ua", c.Request().UserAgent(),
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
