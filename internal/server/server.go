package server

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/hstarorg/lane/internal/errs"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/uptrace/bun"
)

func New(database *bun.DB, uiFS fs.FS, version string) *echo.Echo {
	defaultErrHandler := echo.DefaultHTTPErrorHandler(false)
	e := echo.NewWithConfig(echo.Config{
		Logger:      slog.Default(),
		IPExtractor: echo.ExtractIPDirect(),
		HTTPErrorHandler: func(c *echo.Context, err error) {
			if resp, uwErr := echo.UnwrapResponse(c.Response()); uwErr == nil && resp.Committed {
				return
			}
			var appErr *errs.Error
			if errors.As(err, &appErr) {
				if c.Request().Method == http.MethodHead {
					_ = c.NoContent(appErr.HTTPStatus)
					return
				}
				_ = c.JSON(appErr.HTTPStatus, map[string]string{
					"code":    appErr.Code,
					"message": appErr.Message,
				})
				return
			}
			defaultErrHandler(c, err)
		},
	})

	e.Use(middleware.Recover())
	e.Use(middleware.RequestLogger())
	e.Use(middleware.BodyLimit(4 << 20))
	e.Use(securityHeadersMiddleware)
	e.Use(sameOriginGuard)

	e.GET("/healthz", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})
	e.GET("/readyz", func(c *echo.Context) error {
		if err := database.PingContext(c.Request().Context()); err != nil {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ready"})
	})

	api := e.Group("/api/v1")
	api.GET("/info", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{
			"name":    "lane",
			"version": version,
		})
	})

	registerSPA(e, uiFS)
	return e
}

func securityHeadersMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		h := c.Response().Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		return next(c)
	}
}

func sameOriginGuard(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		req := c.Request()
		switch req.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
			return next(c)
		}
		// Remote agent endpoints authenticate via Bearer tokens, not browser cookies.
		if strings.HasPrefix(req.URL.Path, "/api/v1/agent/") {
			return next(c)
		}
		if site := strings.ToLower(strings.TrimSpace(req.Header.Get("Sec-Fetch-Site"))); site != "" {
			if site != "same-origin" && site != "none" {
				return errs.Forbidden("cross-site request blocked")
			}
		}
		if origin := strings.TrimSpace(req.Header.Get("Origin")); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Host == "" || !strings.EqualFold(u.Host, req.Host) {
				return errs.Forbidden("cross-origin request blocked")
			}
		}
		return next(c)
	}
}

// ConfigureTrustedProxies sets Echo's IPExtractor so c.RealIP() (and auth rate limiting)
// honors X-Forwarded-For only from configured reverse proxy hops.
// Empty raw keeps direct peer extraction; "private" trusts loopback and RFC1918 networks;
// otherwise raw is a comma-separated list of IPs or CIDRs.
func ConfigureTrustedProxies(e *echo.Echo, raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		e.IPExtractor = echo.ExtractIPDirect()
		return nil
	}
	if strings.EqualFold(trimmed, "private") {
		e.IPExtractor = echo.ExtractIPFromXFFHeader(
			echo.TrustLoopback(true),
			echo.TrustLinkLocal(false),
			echo.TrustPrivateNet(true),
		)
		return nil
	}
	opts := []echo.TrustOption{
		echo.TrustLoopback(false),
		echo.TrustLinkLocal(false),
		echo.TrustPrivateNet(false),
	}
	for _, entry := range strings.Split(trimmed, ",") {
		part := strings.TrimSpace(entry)
		if part == "" {
			continue
		}
		if strings.Contains(part, "/") {
			_, ipNet, err := net.ParseCIDR(part)
			if err != nil {
				return errors.New("invalid trusted proxy CIDR: " + part)
			}
			opts = append(opts, echo.TrustIPRange(ipNet))
			continue
		}
		ip := net.ParseIP(part)
		if ip == nil {
			return errors.New("invalid trusted proxy IP: " + part)
		}
		bits := 32
		if ip.To4() == nil {
			bits = 128
		}
		opts = append(opts, echo.TrustIPRange(&net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)}))
	}
	if len(opts) == 3 {
		e.IPExtractor = echo.ExtractIPDirect()
		return nil
	}
	e.IPExtractor = echo.ExtractIPFromXFFHeader(opts...)
	return nil
}

func Start(ctx context.Context, e *echo.Echo, addr string) error {
	sc := echo.StartConfig{
		Address:         addr,
		HideBanner:      true,
		GracefulTimeout: 10 * time.Second,
		BeforeServeFunc: func(s *http.Server) error {
			s.ReadHeaderTimeout = 10 * time.Second
			// Do not set a short global WriteTimeout: it would terminate long-lived SSE and HTTP long-polling streams.
			return nil
		},
	}
	if err := sc.Start(ctx, e); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
