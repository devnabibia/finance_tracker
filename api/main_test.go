package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestParseLimit(t *testing.T) {
	tests := []struct {
		input string
		want  int
		ok    bool
	}{
		{"", 100, true},
		{"1", 1, true},
		{"100", 100, true},
		{"0", 0, false},
		{"101", 0, false},
		{"abc", 0, false},
	}
	for _, tt := range tests {
		got, err := parseLimit(tt.input)
		if (err == nil) != tt.ok || got != tt.want {
			t.Errorf("parseLimit(%q) = (%d, %v), want (%d, ok=%v)", tt.input, got, err, tt.want, tt.ok)
		}
	}
}

func TestParseOffset(t *testing.T) {
	for _, input := range []string{"", "0", "12"} {
		if _, err := parseOffset(input); err != nil {
			t.Errorf("parseOffset(%q) unexpectedly failed: %v", input, err)
		}
	}
	for _, input := range []string{"-1", "abc"} {
		if _, err := parseOffset(input); err == nil {
			t.Errorf("parseOffset(%q) should fail", input)
		}
	}
}

func TestCreateTransactionRejectsInvalidDateAndUnknownFields(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(db); err != nil {
		t.Fatal(err)
	}
	server := &Server{db: db}

	cases := []string{
		`{"description":"Rent","category":"Housing","kind":"expense","amount":12000,"date":"2026-02-30"}`,
		`{"description":"Rent","category":"Housing","kind":"expense","amount":12000,"date":"2026-02-28","unexpected":true}`,
	}
	for _, body := range cases {
		req := httptest.NewRequest(http.MethodPost, "/api/transactions", strings.NewReader(body))
		rec := httptest.NewRecorder()
		server.transactions(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("POST with body %s returned %d, want 400", body, rec.Code)
		}
	}
}

func TestCreateTransactionAcceptsValidRecord(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := migrate(db); err != nil {
		t.Fatal(err)
	}
	server := &Server{db: db}
	body := `{"description":"Client payment","category":"Freelance","kind":"income","amount":12500,"date":"2026-12-02"}`
	req := httptest.NewRequest(http.MethodPost, "/api/transactions", strings.NewReader(body))
	rec := httptest.NewRecorder()
	server.transactions(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST returned %d, want 201; body: %s", rec.Code, rec.Body.String())
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM transactions").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("database contains %d transactions, want 1", count)
	}
}
