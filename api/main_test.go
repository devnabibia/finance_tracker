package main

import (
	"testing"
	"net/http"
	"net/http/httptest"
	"time"
)

func TestParseLimit(t *testing.T) {
	cases := []struct { input string; want int; ok bool }{
		{"",100,true},{"1",1,true},{"100",100,true},{"0",0,false},{"101",0,false},{"abc",0,false},
	}
	for _, tc := range cases {
		got,err:=parseLimit(tc.input)
		if (err==nil)!=tc.ok || got!=tc.want { t.Errorf("parseLimit(%q)=(%d,%v), want (%d, ok=%v)",tc.input,got,err,tc.want,tc.ok) }
	}
}

func TestParseOffset(t *testing.T) {
	for _, input:=range []string{"","0","12"} { if _,err:=parseOffset(input);err!=nil { t.Errorf("parseOffset(%q) failed: %v",input,err) } }
	for _, input:=range []string{"-1","abc"} { if _,err:=parseOffset(input);err==nil { t.Errorf("parseOffset(%q) should fail",input) } }
}

func TestHashToken(t *testing.T) {
	first:=hashToken("session-secret")
	if first=="" || first== "session-secret" { t.Fatal("token must be stored as a one-way hash") }
	if first!=hashToken("session-secret") { t.Fatal("same token should produce a stable lookup hash") }
	if first==hashToken("different-secret") { t.Fatal("different tokens must have different hashes") }
}

func TestValidEmail(t *testing.T) {
	for _, email:=range []string{"person@example.com","dennis.n@example.co.ke"} { if !validEmail(email) { t.Errorf("validEmail(%q) = false",email) } }
	for _, email:=range []string{"","person","@example.com","person@example","person @example.com"} { if validEmail(email) { t.Errorf("validEmail(%q) = true",email) } }
}

func TestAdvanceRecurringDate(t *testing.T) {
	cases := []struct {
		name string
		date time.Time
		frequency string
		want string
	}{
		{"daily", time.Date(2026,1,10,0,0,0,0,time.UTC), "daily", "2026-01-11"},
		{"weekly", time.Date(2026,1,10,0,0,0,0,time.UTC), "weekly", "2026-01-17"},
		{"monthly normal", time.Date(2026,1,15,0,0,0,0,time.UTC), "monthly", "2026-02-15"},
		{"monthly end of month", time.Date(2026,1,31,0,0,0,0,time.UTC), "monthly", "2026-02-28"},
		{"monthly preserves end of month", time.Date(2026,2,28,0,0,0,0,time.UTC), "monthly", "2026-03-31"},
		{"yearly leap day", time.Date(2024,2,29,0,0,0,0,time.UTC), "yearly", "2025-02-28"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := advanceRecurringDate(tc.date, tc.frequency).Format("2006-01-02")
			if got != tc.want { t.Fatalf("advanceRecurringDate() = %s, want %s", got, tc.want) }
		})
	}
}

func TestParseStatementAmount(t *testing.T) {
	cases := []struct { input string; want float64; ok bool }{
		{"1,250.50",1250.50,true},{"KSh 450.00",450,true},{"",0,true},{"-",0,true},{"-10",0,false},{"not-money",0,false},
	}
	for _,tc:=range cases {
		got,ok:=parseStatementAmount(tc.input)
		if ok!=tc.ok || got!=tc.want { t.Errorf("parseStatementAmount(%q)=(%v,%v), want (%v,%v)",tc.input,got,ok,tc.want,tc.ok) }
	}
}

func TestParseMPesaDate(t *testing.T) {
	for _,input:=range []string{"04/12/2026 13:45:00","2026-12-04 13:45:00","04-12-2026 13:45:00"} {
		if _,ok:=parseMPesaDate(input);!ok { t.Errorf("parseMPesaDate(%q) should parse",input) }
	}
	if _,ok:=parseMPesaDate("not-a-date");ok { t.Fatal("invalid date should not parse") }
}

func TestNormalizeCSVHeader(t *testing.T) {
	if got:=normalizeCSVHeader("Receipt No.");got!="receiptno" { t.Fatalf("got %q",got) }
	if got:=normalizeCSVHeader(string([]byte{0xEF,0xBB,0xBF})+"Receipt No.");got!="receiptno" { t.Fatalf("BOM header got %q",got) }
	if got:=normalizeCSVHeader("Paid In (Ksh)");got!="paidinksh" { t.Fatalf("got %q",got) }
}

func TestCategorizeMPesa(t *testing.T) {
	if got:=categorizeMPesa("Monthly salary","income");got!="Salary" { t.Fatalf("got %q",got) }
	if got:=categorizeMPesa("Fuel purchase","expense");got!="Transport" { t.Fatalf("got %q",got) }
}

func TestClampHealth(t *testing.T) {
	cases:=[]struct{input,want float64}{{-10,0},{0,0},{55,55},{100,100},{140,100}}
	for _,tc:=range cases { if got:=clampHealth(tc.input);got!=tc.want { t.Errorf("clampHealth(%v)=%v, want %v",tc.input,got,tc.want) } }
}


func TestSupportedCurrency(t *testing.T) {
	for _, currency := range []string{"KES", "USD", "EUR", "GBP"} {
		if !supportedCurrency(currency) { t.Errorf("%s should be supported", currency) }
	}
	for _, currency := range []string{"", "JPY", "kes", "US"} {
		if supportedCurrency(currency) { t.Errorf("%q should not be supported", currency) }
	}
}


func TestSecurityHeaders(t *testing.T) {
	handler := securityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	for key, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options": "DENY",
		"Referrer-Policy": "no-referrer",
		"Cache-Control": "no-store",
		"Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'",
	} {
		if got := rec.Header().Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}


func TestCORSRejectsMissingFrontendOrigin(t *testing.T) {
	t.Setenv("FRONTEND_ORIGIN", "")
	handler := cors(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	req.Header.Set("Origin", "https://app.example.com")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unconfigured origin status = %d, want %d", rec.Code, http.StatusForbidden)
	}

	preflight := httptest.NewRequest(http.MethodOptions, "/api/auth/login", nil)
	preflight.Header.Set("Origin", "https://app.example.com")
	preflightRec := httptest.NewRecorder()
	handler.ServeHTTP(preflightRec, preflight)
	if preflightRec.Code != http.StatusForbidden {
		t.Fatalf("unconfigured preflight status = %d, want %d", preflightRec.Code, http.StatusForbidden)
	}
}

func TestCORSAllowsNonBrowserRequestsWithoutOrigin(t *testing.T) {
	t.Setenv("FRONTEND_ORIGIN", "")
	called := false
	handler := cors(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || !called {
		t.Fatalf("originless request status=%d, handler called=%v", rec.Code, called)
	}
}

func TestCORSRejectsUnconfiguredAndForeignOrigins(t *testing.T) {
	t.Setenv("FRONTEND_ORIGIN", "https://app.example.com")
	handler := cors(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, origin := range []string{"https://attacker.example", "https://app.example.com.evil"} {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("origin %q: status = %d, want %d", origin, rec.Code, http.StatusForbidden)
		}
	}
	req := httptest.NewRequest(http.MethodOptions, "/api/auth/login", nil)
	req.Header.Set("Origin", "https://app.example.com")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != "https://app.example.com" {
		t.Fatalf("valid preflight failed: status=%d headers=%v", rec.Code, rec.Header())
	}
}
