package biz

import "testing"

func TestParseExprErrors(t *testing.T) {
	ok := []string{``, `ip="1.1.1.1"`, `ip.port IN (80,443)`, `ip.port=6379`, `title~"Demo" && ip.port IN ("80")`, `!(domain="a.com") || country="cn"`}
	bad := []string{`ip=`, `ip="1" garbage`, `(ip="1"`, `ip.port IN (80,`, `&& ip="1"`}
	for _, q := range ok {
		toks, err := Tokenize(q)
		if err != nil {
			t.Fatalf("%q tokenize: %v", q, err)
		}
		e, err := ParseExpr(toks)
		if err != nil {
			t.Errorf("%q: unexpected error %v", q, err)
		}
		if q != "" && e == nil {
			t.Errorf("%q: nil expr", q)
		}
	}
	for _, q := range bad {
		toks, err := Tokenize(q)
		if err != nil {
			continue
		}
		if _, err := ParseExpr(toks); err == nil {
			t.Errorf("%q: expected syntax error", q)
		}
	}
}

func TestIsSafeQueryFields(t *testing.T) {
	if !IsSafeQuery([]QueryCond{{Field: "ip.port", Op: "=", Value: "80"}, {Field: "title", Op: "~", Value: "x"}}) {
		t.Error("ip.port/title should be allowed")
	}
	if IsSafeQuery([]QueryCond{{Field: "x'); drop", Op: "=", Value: "1"}}) {
		t.Error("invalid field should be rejected")
	}
}
