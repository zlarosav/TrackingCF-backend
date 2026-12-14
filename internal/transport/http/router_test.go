package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/zlarosav/trackingcf-backend/internal/config"
	"github.com/zlarosav/trackingcf-backend/internal/transport/http/handler"
)

func newTestRouter() http.Handler {
	cfg := &config.Config{
		Env:                  "test",
		JWTSecret:            "unit_test_secret",
		AllowedOrigins:       []string{"http://localhost:3000"},
		AllowCloudflarePages: true,
	}
	handlers := Handlers{
		Health:        handler.NewHealthHandler(nil),
		Users:         handler.NewUsersHandler(nil),
		Submissions:   handler.NewSubmissionsHandler(nil),
		Contests:      handler.NewContestsHandler(nil),
		Notifications: handler.NewNotificationsHandler(nil, nil),
		Chat:          handler.NewChatHandler(nil, nil),
		Admin:         handler.NewAdminHandler(nil, nil, nil),
		Accounts:      handler.NewAccountsHandler(nil, nil, nil),
	}
	return NewRouter(cfg, handlers, nil, func(_ context.Context, accountID int) (bool, error) {
		return accountID == 1, nil
	})
}

func TestRouterBuildHealthAuthAndCORS(t *testing.T) {
	r := newTestRouter()

	// 1. Health check
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("/api/health status = %d, want 200", w.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body["success"] != true {
		t.Fatalf("unexpected /api/health body: %s", w.Body.String())
	}

	// 2. Unknown endpoint -> 404 JSON
	req404 := httptest.NewRequest(http.MethodGet, "/api/unknown-route", nil)
	w404 := httptest.NewRecorder()
	r.ServeHTTP(w404, req404)
	if w404.Code != http.StatusNotFound {
		t.Fatalf("404 status = %d, want 404", w404.Code)
	}

	// 3. Protected admin route without token -> 401
	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
	wUnauth := httptest.NewRecorder()
	r.ServeHTTP(wUnauth, reqUnauth)
	if wUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("missing auth status = %d, want 401", wUnauth.Code)
	}

	// 4. Protected admin route with invalid token -> 400
	reqBadTok := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
	reqBadTok.Header.Set("Authorization", "Bearer invalid.jwt.token")
	wBadTok := httptest.NewRecorder()
	r.ServeHTTP(wBadTok, reqBadTok)
	if wBadTok.Code != http.StatusBadRequest {
		t.Fatalf("invalid token status = %d, want 400", wBadTok.Code)
	}

	// 5. Cloudflare Pages CORS preflight allowed
	reqCORS := httptest.NewRequest(http.MethodOptions, "/api/health", nil)
	reqCORS.Header.Set("Origin", "https://trackingcf.pages.dev")
	wCORS := httptest.NewRecorder()
	r.ServeHTTP(wCORS, reqCORS)
	if wCORS.Code != http.StatusNoContent {
		t.Fatalf("CORS preflight status = %d, want 204", wCORS.Code)
	}
	if got := wCORS.Header().Get("Access-Control-Allow-Origin"); got != "https://trackingcf.pages.dev" {
		t.Fatalf("Allow-Origin = %q, want https://trackingcf.pages.dev", got)
	}

	// 6. Disallowed CORS origin rejected with 403
	reqBadCORS := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	reqBadCORS.Header.Set("Origin", "https://evil.example.com")
	wBadCORS := httptest.NewRecorder()
	r.ServeHTTP(wBadCORS, reqBadCORS)
	if wBadCORS.Code != http.StatusForbidden {
		t.Fatalf("disallowed CORS status = %d, want 403", wBadCORS.Code)
	}

	// 7. User JWT must be rejected on /api/admin/* with 403 Forbidden
	userTok, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"role":       "user",
		"account_id": 42,
		"username":   "alice",
		"exp":        time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte("unit_test_secret"))

	reqUserOnAdmin := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
	reqUserOnAdmin.Header.Set("Authorization", "Bearer "+userTok)
	wUserOnAdmin := httptest.NewRecorder()
	r.ServeHTTP(wUserOnAdmin, reqUserOnAdmin)
	if wUserOnAdmin.Code != http.StatusForbidden {
		t.Fatalf("user token on /api/admin/users status = %d, want 403", wUserOnAdmin.Code)
	}

	// 8. Admin JWT must be rejected on /api/account/* with 403 Forbidden
	adminTok, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"role":     "admin",
		"id":       1,
		"username": "admin",
		"exp":      time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte("unit_test_secret"))

	reqAdminOnAccount := httptest.NewRequest(http.MethodGet, "/api/account/me", nil)
	reqAdminOnAccount.Header.Set("Authorization", "Bearer "+adminTok)
	wAdminOnAccount := httptest.NewRecorder()
	r.ServeHTTP(wAdminOnAccount, reqAdminOnAccount)
	if wAdminOnAccount.Code != http.StatusForbidden {
		t.Fatalf("admin token on /api/account/me status = %d, want 403", wAdminOnAccount.Code)
	}
}
