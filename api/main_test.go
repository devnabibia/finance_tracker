package main

import (
	"testing"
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
