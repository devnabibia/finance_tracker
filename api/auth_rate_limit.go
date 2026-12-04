package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

var authRateLimitCalls atomic.Uint64

func migrateAuthRateLimits(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS auth_rate_limits (
		bucket_hash CHAR(64) PRIMARY KEY,
		window_started_at TIMESTAMPTZ NOT NULL,
		attempts INTEGER NOT NULL CHECK (attempts > 0)
	)`)
	if err != nil {
		return err
	}
	_, err = db.Exec(`CREATE INDEX IF NOT EXISTS auth_rate_limits_window_idx ON auth_rate_limits(window_started_at)`)
	return err
}

// authRateLimit uses PostgreSQL-backed counters so limits are shared by all API
// instances. Email-based buckets protect individual accounts without trusting
// client-supplied forwarding headers.
func authRateLimit(db *sql.DB, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			next.ServeHTTP(w, r)
			return
		}

		path := r.URL.Path
		limit, window := 0, time.Duration(0)
		switch path {
		case "/api/auth/login":
			limit, window = 10, 15*time.Minute
		case "/api/auth/register":
			limit, window = 5, time.Hour
		case "/api/auth/forgot-password":
			limit, window = 3, 15*time.Minute
		case "/api/auth/reset-password":
			limit, window = 10, 15*time.Minute
		default:
			next.ServeHTTP(w, r)
			return
		}

		body, err := io.ReadAll(io.LimitReader(r.Body, (1<<20)+1))
		if err != nil {
			http.Error(w, "Could not read request", http.StatusBadRequest)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		if len(body) > 1<<20 {
			next.ServeHTTP(w, r)
			return
		}

		var input struct {
			Email string `json:"email"`
		}
		_ = json.Unmarshal(body, &input)
		identity := strings.ToLower(strings.TrimSpace(input.Email))
		if identity == "" {
			identity = clientAddress(r)
		}
		key := path + ":" + identity
		sum := sha256.Sum256([]byte(key))
		bucket := hex.EncodeToString(sum[:])

		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		var attempts int
		var started time.Time
		err = db.QueryRowContext(ctx, `INSERT INTO auth_rate_limits(bucket_hash,window_started_at,attempts)
			VALUES($1,NOW(),1)
			ON CONFLICT(bucket_hash) DO UPDATE SET
				window_started_at=CASE
					WHEN auth_rate_limits.window_started_at <= NOW() - ($2 * INTERVAL '1 second') THEN NOW()
					ELSE auth_rate_limits.window_started_at
				END,
				attempts=CASE
					WHEN auth_rate_limits.window_started_at <= NOW() - ($2 * INTERVAL '1 second') THEN 1
					ELSE auth_rate_limits.attempts + 1
				END
			RETURNING attempts,window_started_at`, bucket, int64(window.Seconds())).Scan(&attempts, &started)
		if err != nil {
			http.Error(w, "Authentication service temporarily unavailable", http.StatusServiceUnavailable)
			return
		}

		if authRateLimitCalls.Add(1)%500 == 0 {
			_, _ = db.ExecContext(ctx, "DELETE FROM auth_rate_limits WHERE window_started_at < NOW() - INTERVAL '48 hours'")
		}
		if attempts > limit {
			retry := int(time.Until(started.Add(window)).Seconds())
			if retry < 1 {
				retry = 1
			}
			w.Header().Set("Retry-After", strconvItoa(retry))
			writeJSON(w, http.StatusTooManyRequests, map[string]string{
				"error": "Too many authentication attempts. Please wait before trying again.",
			})
			return
		}

		next.ServeHTTP(w, r)
	})
}

func clientAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func strconvItoa(value int) string {
	return fmt.Sprintf("%d", value)
}
