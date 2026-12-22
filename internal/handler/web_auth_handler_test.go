package handler

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"fiberbackend/config"
	apperrors "fiberbackend/internal/apperror"
	"fiberbackend/internal/model"

	"github.com/gofiber/fiber/v3"
)

func newWebAuthHandler(svc *mockAuthService, frontendURL string) *WebAuthHandler {
	return NewWebAuthHandler(svc, &mockAuthActivityService{}, config.FrontendConfig{URL: frontendURL}, time.Minute)
}

// postWithCookies calls one handler with each cookies entry as its own Cookie
// header.
func postWithCookies(t *testing.T, call fiber.Handler, body string, cookies ...string) (int, string, http.Header) {
	t.Helper()
	app := fiber.New()
	app.Post("/x", call)
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/x", strings.NewReader(body))
	req.Header.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	for _, cookie := range cookies {
		req.Header.Add(fiber.HeaderCookie, cookie)
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(raw), resp.Header
}

// refreshCookie returns the only Set-Cookie of a response, or nil.
func refreshCookie(t *testing.T, header http.Header) *http.Cookie {
	t.Helper()
	cookies := (&http.Response{Header: header}).Cookies()
	if len(cookies) == 0 {
		return nil
	}
	if len(cookies) > 1 {
		t.Fatalf("got %d cookies, want one", len(cookies))
	}
	return cookies[0]
}

// cookieCleared reports whether browsers delete the cookie.
func cookieCleared(c *http.Cookie) bool {
	return c != nil && c.Value == "" && (c.MaxAge < 0 || (!c.Expires.IsZero() && c.Expires.Before(time.Now())))
}

func issueTestTokens() (string, string, *model.User, error) {
	return "access-123", "pl_secret", &model.User{ID: "user-1", Email: "user@example.com"}, nil
}

func TestWebAuthTokenIsInCookieAndNeverInBody(t *testing.T) {
	svc := &mockAuthService{
		loginFn: func(context.Context, string, string, string, string) (string, string, *model.User, error) {
			return issueTestTokens()
		},
		refreshTokenFn: func(_ context.Context, token string) (string, string, *model.User, error) {
			if token != "pl_old" {
				t.Errorf("refreshed %q, want the cookie's token", token)
			}
			return issueTestTokens()
		},
		exchangeOAuthCodeFn: func(context.Context, string) (string, string, *model.User, error) {
			return issueTestTokens()
		},
	}

	for _, env := range []struct {
		url, oldCookie, name string
		secure               bool
	}{
		{"https://pilput.net", "__Host-refresh_token=pl_old", "__Host-refresh_token", true},
		{"http://localhost:3000", "refresh_token=pl_old", "refresh_token", false},
	} {
		h := newWebAuthHandler(svc, env.url)
		for name, tc := range map[string]struct {
			call fiber.Handler
			body string
		}{
			"login":    {h.Login, `{"identifier":"cecep","password":"secret123"}`},
			"refresh":  {h.Refresh, ""},
			"exchange": {h.ExchangeOAuthCode, `{"code":"oc_x"}`},
		} {
			t.Run(name+" "+env.url, func(t *testing.T) {
				// HTTP/2 clients may split cookies over several headers.
				status, body, header := postWithCookies(t, tc.call, tc.body, "a=1; b=2", env.oldCookie)
				if status != http.StatusOK {
					t.Fatalf("status=%d body=%s", status, body)
				}
				got := refreshCookie(t, header)
				if got == nil || got.Name != env.name || got.Value != "pl_secret" || got.Path != "/" || got.Domain != "" ||
					got.MaxAge != 60 || !got.HttpOnly || got.Secure != env.secure || got.SameSite != http.SameSiteStrictMode {
					t.Errorf("cookie = %+v", got)
				}
				if got := header.Get(fiber.HeaderCacheControl); got != "no-store" {
					t.Errorf("Cache-Control = %q, want no-store", got)
				}
				if strings.Contains(body, "pl_secret") || strings.Contains(body, "refresh_token") || !strings.Contains(body, "access-123") {
					t.Errorf("body = %s", body)
				}
			})
		}
	}
}

func TestWebRefreshIgnoresTokenInBodyAndEmptyCookie(t *testing.T) {
	h := newWebAuthHandler(&mockAuthService{
		refreshTokenFn: func(context.Context, string) (string, string, *model.User, error) {
			t.Error("must not look up a token")
			return "", "", nil, apperrors.ErrInvalidToken
		},
	}, "https://pilput.net")

	// The plain cookie name is not accepted when the frontend uses https.
	for _, cookie := range []string{"", "__Host-refresh_token=", "refresh_token=pl_plain"} {
		status, raw, _ := postWithCookies(t, h.Refresh, `{"refresh_token":"pl_body"}`, cookie)
		if out := decodeAuthResponse(t, raw); status != http.StatusUnauthorized || out.Message != "Invalid or expired refresh token" {
			t.Errorf("cookie %q: status=%d message=%q", cookie, status, out.Message)
		}
	}
}

func TestWebRefreshClearsCookieOnlyForDeadSessions(t *testing.T) {
	for _, tc := range []struct {
		err        error
		wantStatus int
		wantClear  bool
	}{
		{apperrors.ErrInvalidToken, http.StatusUnauthorized, true},
		{apperrors.ErrTokenExpired, http.StatusUnauthorized, true},
		{errors.New("connection refused"), http.StatusInternalServerError, false},
	} {
		h := newWebAuthHandler(&mockAuthService{
			refreshTokenFn: func(context.Context, string) (string, string, *model.User, error) {
				return "", "", nil, tc.err
			},
		}, "https://pilput.net")
		status, _, header := postWithCookies(t, h.Refresh, "", "__Host-refresh_token=pl_old")
		cookie := refreshCookie(t, header)
		cleared := cookieCleared(cookie)
		if !cleared && cookie != nil {
			t.Errorf("unexpected cookie %+v", cookie)
		}
		if status != tc.wantStatus || cleared != tc.wantClear {
			t.Errorf("%v: status=%d cleared=%v", tc.err, status, cleared)
		}
	}
}

func TestWebLogoutAlwaysClearsCookie(t *testing.T) {
	for _, tc := range []struct {
		cookie, wantToken string
		err               error
	}{
		{"", "", nil},
		{"__Host-refresh_token=pl_old", "pl_old", nil},
		{"__Host-refresh_token=pl_old", "pl_old", errors.New("connection refused")},
	} {
		var gotToken string
		h := newWebAuthHandler(&mockAuthService{
			logoutByTokenFn: func(_ context.Context, token string) (string, error) {
				gotToken = token
				return "user-1", tc.err
			},
		}, "https://pilput.net")
		status, _, header := postWithCookies(t, h.Logout, "", tc.cookie)
		got := refreshCookie(t, header)
		if status != http.StatusOK || !cookieCleared(got) || gotToken != tc.wantToken ||
			got.Name != "__Host-refresh_token" || got.Path != "/" || !got.Secure || !got.HttpOnly {
			t.Errorf("%+v: status=%d cookie=%+v token=%q", tc, status, got, gotToken)
		}
	}
}

func TestJSONRefreshIgnoresWebCookie(t *testing.T) {
	h := NewAuthHandler(&mockAuthService{
		refreshTokenFn: func(context.Context, string) (string, string, *model.User, error) {
			t.Error("must not read the web cookie")
			return "", "", nil, apperrors.ErrInvalidToken
		},
	}, &mockAuthActivityService{}, config.FrontendConfig{})
	status, raw, _ := postWithCookies(t, h.RefreshToken, "{}", "__Host-refresh_token=pl_cookie; refresh_token=pl_cookie")
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", status, raw)
	}
}
