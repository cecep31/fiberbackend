package middleware

import (
	"net/url"
	"strings"

	"fiberbackend/pkg/response"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
)

// webAuthPrefix covers the cookie-based browser session routes
// (handler.WebAuthHandler).
const webAuthPrefix = "/api/auth/web/"

// FrontendOrigin returns the scheme://host[:port] of rawURL (FRONTEND_URL) the
// way browsers send it in Origin. It returns "" when rawURL is not an absolute
// http(s) URL with an ASCII host (write internationalized domains as
// punycode), which disables the web session routes.
func FrontendOrigin(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" {
		return ""
	}

	// Browsers leave out the scheme's default port.
	host := strings.TrimSuffix(strings.ToLower(u.Host), ":")
	switch u.Scheme { // url.Parse lowercases it
	case "http":
		host = strings.TrimSuffix(host, ":80")
	case "https":
		host = strings.TrimSuffix(host, ":443")
	default:
		return ""
	}
	for i := range len(host) {
		if host[i] >= 0x80 {
			return ""
		}
	}
	return u.Scheme + "://" + host
}

// RequireOrigin is the CSRF guard of the web session routes. SameSite alone
// does not stop other pilput.net subdomains (they are same-site), so Origin
// must match exactly. Browsers always send it on POST; a missing one is
// rejected. An empty allowed origin rejects every request.
func RequireOrigin(allowed string) fiber.Handler {
	return func(c fiber.Ctx) error {
		if allowed == "" || c.Get(fiber.HeaderOrigin) != allowed {
			return response.Forbidden(c, "Origin not allowed")
		}
		return c.Next()
	}
}

// corsMiddleware applies the general, credential-free CORS policy, except that
// the frontend (and only it) may send and receive cookies on the web session
// routes. The general policy may be "*", which browsers reject for
// credentialed requests.
func corsMiddleware(allowOrigins []string, frontendOrigin string) fiber.Handler {
	general := cors.New(cors.Config{AllowOrigins: allowOrigins})
	if frontendOrigin == "" {
		return general
	}
	webAuth := cors.New(cors.Config{
		AllowOrigins:     []string{frontendOrigin},
		AllowCredentials: true,
	})

	return func(c fiber.Ctx) error {
		if strings.HasPrefix(c.Path(), webAuthPrefix) && c.Get(fiber.HeaderOrigin) == frontendOrigin {
			return webAuth(c)
		}
		return general(c)
	}
}
