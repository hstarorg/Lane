package server

import (
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/labstack/echo/v5"
)

func registerSPA(e *echo.Echo, uiFS fs.FS) {
	if uiFS == nil {
		devRoot := func(c *echo.Context) error {
			if c.Request().Method == http.MethodHead {
				return c.NoContent(http.StatusOK)
			}
			return c.JSON(http.StatusOK, map[string]string{
				"message": "Lane API dev server running. Visit http://localhost:5173 for web UI.",
			})
		}
		e.GET("/", devRoot)
		e.HEAD("/", devRoot)
		return
	}

	handleSPA := func(c *echo.Context) error {
		reqPath := strings.TrimPrefix(path.Clean("/"+c.Request().URL.Path), "/")

		if reqPath == "api" || strings.HasPrefix(reqPath, "api/") || reqPath == "healthz" || reqPath == "readyz" {
			return echo.ErrNotFound
		}

		if reqPath != "" && reqPath != "index.html" {
			if info, err := fs.Stat(uiFS, reqPath); err == nil && !info.IsDir() {
				if strings.HasPrefix(reqPath, "assets/") {
					c.Response().Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				return c.FileFS(reqPath, uiFS)
			}
			if strings.HasPrefix(reqPath, "assets/") {
				return echo.ErrNotFound
			}
		}

		c.Response().Header().Set("Cache-Control", "no-cache")
		return c.FileFS("index.html", uiFS)
	}

	e.GET("/*", handleSPA)
	e.HEAD("/*", handleSPA)
}
