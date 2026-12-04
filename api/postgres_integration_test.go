package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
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
