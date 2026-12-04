package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/crypto/bcrypt"
)

// TestPostgresCurrencyAggregations exercises the real schema and the SQL used
// by summary and budget reporting. It runs only when TEST_DATABASE_URL is set.
func TestPostgresCurrencyAggregations(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(2)
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("connect to test PostgreSQL: %v", err)
	}
	if err := migrate(db); err != nil {
		t.Fatalf("base migration: %v", err)
	}
	if err := migrateFinance20(db); err != nil {
		t.Fatalf("Finance Tracker 2.0 migration: %v", err)
	}

	email := fmt.Sprintf("integration-%d@example.test", time.Now().UnixNano())
	var userID int64
	if err := db.QueryRowContext(ctx,
		"INSERT INTO users(name,email,password_hash) VALUES($1,$2,$3) RETURNING id",
		"Integration Test", email, "not-a-login-hash").Scan(&userID); err != nil {
		t.Fatal(err)
	}
	defer db.ExecContext(context.Background(), "DELETE FROM users WHERE id=$1", userID)

	_, err = db.ExecContext(ctx, `INSERT INTO transactions
		(user_id,description,category,kind,amount,currency,exchange_rate_to_kes,date)
		VALUES
		($1,'USD salary','Salary','income',100,'USD',150,CURRENT_DATE),
		($1,'KES groceries','Food','expense',3000,'KES',1,CURRENT_DATE),
		($1,'EUR travel','Travel','expense',10,'EUR',160,CURRENT_DATE)`, userID)
	if err != nil {
		t.Fatalf("insert mixed-currency transactions: %v", err)
	}
	_, err = db.ExecContext(ctx,
		"INSERT INTO budgets(user_id,category,month,amount) VALUES($1,'Food',date_trunc('month',CURRENT_DATE)::date,5000)",
		userID)
	if err != nil {
		t.Fatal(err)
	}

	server := &Server{db: db}
	user := User{ID: userID, Name: "Integration Test", Email: email}
	request := func(handler http.HandlerFunc, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req = req.WithContext(context.WithValue(req.Context(), userContextKey, user))
		rec := httptest.NewRecorder()
		handler(rec, req)
		return rec
	}

	summaryRec := request(server.summary, "/api/summary")
	if summaryRec.Code != http.StatusOK {
		t.Fatalf("summary status=%d body=%s", summaryRec.Code, summaryRec.Body.String())
	}
	var summary Summary
	if err := json.Unmarshal(summaryRec.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	// 100 USD * 150 KES - 3,000 KES - 10 EUR * 160 KES.
	if summary.Income != 15000 || summary.Expenses != 4600 || summary.Balance != 10400 {
		t.Fatalf("unexpected KES summary: income=%.2f expenses=%.2f balance=%.2f",
			summary.Income, summary.Expenses, summary.Balance)
	}

	budgetRec := request(server.budgets, "/api/budgets?month="+time.Now().Format("2006-01"))
	if budgetRec.Code != http.StatusOK {
		t.Fatalf("budgets status=%d body=%s", budgetRec.Code, budgetRec.Body.String())
	}
	var budgets []Budget
	if err := json.Unmarshal(budgetRec.Body.Bytes(), &budgets); err != nil {
		t.Fatal(err)
	}
	if len(budgets) != 1 || budgets[0].Spent != 3000 || budgets[0].Remaining != 2000 {
		t.Fatalf("unexpected budget aggregation: %+v", budgets)
	}
}


// TestPostgresPasswordResetIsSingleUse verifies that a reset code changes the
// password, revokes existing sessions, and cannot be replayed.
func TestPostgresPasswordResetIsSingleUse(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" { t.Skip("TEST_DATABASE_URL is not configured") }
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := sql.Open("pgx", dsn)
	if err != nil { t.Fatal(err) }
	defer db.Close()
	db.SetMaxOpenConns(2)
	if err := db.PingContext(ctx); err != nil { t.Fatal(err) }
	if err := migrate(db); err != nil { t.Fatal(err) }
	if err := migrateFinance20(db); err != nil { t.Fatal(err) }

	email := fmt.Sprintf("reset-integration-%d@example.test", time.Now().UnixNano())
	var userID int64
	if err := db.QueryRowContext(ctx, "INSERT INTO users(name,email,password_hash) VALUES($1,$2,$3) RETURNING id",
		"Reset Integration", email, "old-hash").Scan(&userID); err != nil { t.Fatal(err) }
	defer db.ExecContext(context.Background(), "DELETE FROM users WHERE id=$1", userID)

	const secret = "integration-reset-secret"
	const code = "482159"
	t.Setenv("RESET_CODE_SECRET", secret)
	if _, err := db.ExecContext(ctx, "INSERT INTO password_resets(user_id,code_hash,expires_at) VALUES($1,$2,NOW()+INTERVAL '10 minutes')",
		userID, resetCodeHash(secret, userID, code)); err != nil { t.Fatal(err) }
	if _, err := db.ExecContext(ctx, "INSERT INTO sessions(user_id,token_hash,expires_at) VALUES($1,$2,NOW()+INTERVAL '1 day')",
		userID, hashToken("existing-session-token")); err != nil { t.Fatal(err) }

	server := &Server{db: db}
	call := func() *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"email":%q,"code":%q,"password":"new-secure-password"}`, email, code)
		req := httptest.NewRequest(http.MethodPost, "/api/auth/reset-password", strings.NewReader(body))
		rec := httptest.NewRecorder()
		server.resetPassword(rec, req)
		return rec
	}
	first := call()
	if first.Code != http.StatusOK { t.Fatalf("first reset status=%d body=%s", first.Code, first.Body.String()) }
	var passwordHash string
	if err := db.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id=$1", userID).Scan(&passwordHash); err != nil { t.Fatal(err) }
	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte("new-secure-password")); err != nil {
		t.Fatal("password hash was not updated")
	}
	var sessions int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sessions WHERE user_id=$1", userID).Scan(&sessions); err != nil { t.Fatal(err) }
	if sessions != 0 { t.Fatalf("expected sessions to be revoked, got %d", sessions) }

	replay := call()
	if replay.Code != http.StatusBadRequest { t.Fatalf("replayed reset code status=%d, want %d", replay.Code, http.StatusBadRequest) }
}


// TestPostgresConcurrentPasswordResetReplay ensures concurrent requests cannot
// consume the same reset code more than once.
func TestPostgresConcurrentPasswordResetReplay(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" { t.Skip("TEST_DATABASE_URL is not configured") }
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := sql.Open("pgx", dsn)
	if err != nil { t.Fatal(err) }
	defer db.Close()
	db.SetMaxOpenConns(10)
	if err := db.PingContext(ctx); err != nil { t.Fatal(err) }
	if err := migrate(db); err != nil { t.Fatal(err) }
	if err := migrateFinance20(db); err != nil { t.Fatal(err) }

	email := fmt.Sprintf("reset-race-%d@example.test", time.Now().UnixNano())
	var userID int64
	if err := db.QueryRowContext(ctx, "INSERT INTO users(name,email,password_hash) VALUES($1,$2,$3) RETURNING id",
		"Reset Race", email, "old-hash").Scan(&userID); err != nil { t.Fatal(err) }
	defer db.ExecContext(context.Background(), "DELETE FROM users WHERE id=$1", userID)

	const secret = "integration-reset-secret"
	const code = "735192"
	t.Setenv("RESET_CODE_SECRET", secret)
	if _, err := db.ExecContext(ctx, "INSERT INTO password_resets(user_id,code_hash,expires_at) VALUES($1,$2,NOW()+INTERVAL '10 minutes')",
		userID, resetCodeHash(secret, userID, code)); err != nil { t.Fatal(err) }

	server := &Server{db: db}
	const attempts = 8
	start := make(chan struct{})
	statuses := make(chan int, attempts)
	for i := 0; i < attempts; i++ {
		go func() {
			<-start
			body := fmt.Sprintf(`{"email":%q,"code":%q,"password":"new-secure-password"}`, email, code)
			req := httptest.NewRequest(http.MethodPost, "/api/auth/reset-password", strings.NewReader(body))
			rec := httptest.NewRecorder()
			server.resetPassword(rec, req)
			statuses <- rec.Code
		}()
	}
	close(start)

	successes, rejected := 0, 0
	for i := 0; i < attempts; i++ {
		select {
		case status := <-statuses:
			switch status {
			case http.StatusOK:
				successes++
			case http.StatusBadRequest:
				rejected++
			default:
				t.Fatalf("unexpected concurrent reset status: %d", status)
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for concurrent password reset requests")
		}
	}
	if successes != 1 || rejected != attempts-1 {
		t.Fatalf("expected exactly one successful reset and %d rejections; got successes=%d rejected=%d",
			attempts-1, successes, rejected)
	}
}
