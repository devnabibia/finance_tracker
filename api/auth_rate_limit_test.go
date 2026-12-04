package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestPostgresAuthRateLimit(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(2)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("connect to test PostgreSQL: %v", err)
	}
	if err := migrateAuthRateLimits(db); err != nil {
		t.Fatalf("create rate-limit schema: %v", err)
	}

	email := fmt.Sprintf("rate-limit-%d@example.test", time.Now().UnixNano())
	handler := authRateLimit(db, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	for attempt := 1; attempt <= 10; attempt++ {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"email":"`+email+`","password":"invalid"}`))
		req.RemoteAddr = "192.0.2.10:12345"
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != http.StatusNoContent {
			t.Fatalf("attempt %d: expected request to pass, got %d: %s", attempt, res.Code, res.Body.String())
		}
	}

	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"email":"`+email+`","password":"invalid"}`))
	req.RemoteAddr = "192.0.2.10:12345"
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusTooManyRequests {
		t.Fatalf("11th attempt: expected 429, got %d", res.Code)
	}
	if res.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header")
	}

	sum := sha256.Sum256([]byte("/api/auth/login:" + email))
	bucket := hex.EncodeToString(sum[:])
	if _, err := db.ExecContext(ctx, "UPDATE auth_rate_limits SET window_started_at=NOW()-INTERVAL '16 minutes' WHERE bucket_hash=$1", bucket); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"email":"`+email+`","password":"invalid"}`))
	req.RemoteAddr = "192.0.2.10:12345"
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusNoContent {
		t.Fatalf("request after window expiry: expected 204, got %d", res.Code)
	}
}
