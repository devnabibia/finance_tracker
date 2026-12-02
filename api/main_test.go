package main

import "testing"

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
