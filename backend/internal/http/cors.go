package http

import (
	stdhttp "net/http"
	"net/url"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"

	"drop-the-needle/backend/internal/game"
)

func normalizeOrigin(origin string) string {
	return strings.TrimRight(strings.TrimSpace(origin), "/")
}

// allowedOrigins returns the configured web origin plus its loopback alias so
// local development works whether the browser uses localhost or 127.0.0.1.
func allowedOrigins(webOrigin string) []string {
	normalized := normalizeOrigin(webOrigin)
	if normalized == "" {
		return nil
	}
	origins := []string{normalized}
	parsed, err := url.Parse(normalized)
	if err != nil {
		return origins
	}
	switch parsed.Hostname() {
	case "localhost":
		parsed.Host = strings.Replace(parsed.Host, "localhost", "127.0.0.1", 1)
		origins = append(origins, parsed.String())
	case "127.0.0.1":
		parsed.Host = strings.Replace(parsed.Host, "127.0.0.1", "localhost", 1)
		origins = append(origins, parsed.String())
	}
	return origins
}

// CORSMiddleware permits credentialed requests from the configured frontend
// origin. This is required when the SPA and API are deployed on different
// origins (for example Vercel + Render).
func CORSMiddleware(webOrigin string) echo.MiddlewareFunc {
	return middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins: allowedOrigins(webOrigin),
		AllowMethods: []string{
			stdhttp.MethodGet,
			stdhttp.MethodHead,
			stdhttp.MethodPost,
			stdhttp.MethodPut,
			stdhttp.MethodPatch,
			stdhttp.MethodDelete,
			stdhttp.MethodOptions,
		},
		AllowHeaders: []string{
			echo.HeaderOrigin,
			echo.HeaderContentType,
			echo.HeaderAccept,
			echo.HeaderAuthorization,
			"X-Requested-With",
		},
		AllowCredentials: true,
		MaxAge:           600,
	})
}

// OriginGuard rejects state-changing requests from origins other than the
// configured web origin. Cross-site cookies are SameSite=None in production,
// so this prevents simple form/CSRF requests from other sites.
func OriginGuard(webOrigin string) echo.MiddlewareFunc {
	allowed := allowedOrigins(webOrigin)
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			switch c.Request().Method {
			case stdhttp.MethodGet, stdhttp.MethodHead, stdhttp.MethodOptions:
				return next(c)
			}
			origin := normalizeOrigin(c.Request().Header.Get(echo.HeaderOrigin))
			if origin == "" {
				return next(c)
			}
			for _, candidate := range allowed {
				if strings.EqualFold(origin, candidate) {
					return next(c)
				}
			}
			return c.JSON(stdhttp.StatusForbidden, &game.Error{
				Code:    "forbidden_origin",
				Message: "This request origin is not allowed.",
			})
		}
	}
}
