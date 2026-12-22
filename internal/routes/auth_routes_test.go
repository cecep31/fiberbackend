package routes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"fiberbackend/config"
	"fiberbackend/internal/handler"
	"fiberbackend/internal/middleware"

	"github.com/gofiber/fiber/v3"
)

const testWebOrigin = "https://pilput.net"

// newAuthRoutesApp registers the auth routes without services, so these tests
// cover only what happens before a service is called.
func newAuthRoutesApp() *fiber.App {
	conf := &config.Config{Frontend: config.FrontendConfig{URL: testWebOrigin}}
	r := &Routes{
		config:         conf,
		authHandler:    handler.NewAuthHandler(nil, nil, conf.Frontend),
		webAuthHandler: handler.NewWebAuthHandler(nil, nil, conf.Frontend, time.Hour),
		authMiddleware: middleware.NewAuthMiddleware(conf, nil),
	}
	app := fiber.New(middleware.AppConfig(conf))
	r.setupAuthRoutes(app.Group("/api"))
	return app
}

func postAuth(t *testing.T, app *fiber.App, path, origin string) int {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path, strings.NewReader("{}"))
	req.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	if origin != "" {
		req.Header.Set(fiber.HeaderOrigin, origin)
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

func TestWebAuthRejectsOtherOrMissingOrigins(t *testing.T) {
	app := newAuthRoutesApp()
	for _, path := range []string{
		"/api/auth/web/login",
		"/api/auth/web/refresh",
		"/api/auth/web/logout",
		"/api/auth/web/oauth/exchange",
	} {
		for _, origin := range []string{
			"",
			"null",
			"http://pilput.net",
			"https://storage.pilput.net",
			"https://pilput.net.evil.com",
		} {
			if code := postAuth(t, app, path, origin); code != http.StatusForbidden {
				t.Errorf("%s from %q = %d, want 403", path, origin, code)
			}
		}
	}

	// None of the rejected logins used up the budget of 5: the request still
	// reaches body validation.
	if code := postAuth(t, app, "/api/auth/web/login", testWebOrigin); code != http.StatusUnprocessableEntity {
		t.Fatalf("login from the frontend = %d, want 422", code)
	}
}

func TestWebAndJSONLoginShareOneBudget(t *testing.T) {
	app := newAuthRoutesApp()
	for i := range 5 {
		path := "/api/auth/login"
		if i%2 == 0 {
			path = "/api/auth/web/login"
		}
		if code := postAuth(t, app, path, testWebOrigin); code != http.StatusUnprocessableEntity {
			t.Fatalf("login %d = %d, want 422", i+1, code)
		}
	}
	for _, path := range []string{"/api/auth/login", "/api/auth/web/login"} {
		if code := postAuth(t, app, path, testWebOrigin); code != http.StatusTooManyRequests {
			t.Errorf("%s = %d, want 429", path, code)
		}
	}
}

// A GitHub code must not be redeemable for a refresh token in a body.
func TestJSONOAuthExchangeRouteIsRemoved(t *testing.T) {
	if code := postAuth(t, newAuthRoutesApp(), "/api/auth/oauth/exchange", testWebOrigin); code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", code)
	}
}
