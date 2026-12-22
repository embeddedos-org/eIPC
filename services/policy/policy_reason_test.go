// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package policy

import (
	"fmt"
	"testing"

	"github.com/embeddedos-org/eipc/services/audit"
)

type recordingAudit struct {
	entries []audit.Entry
}

func (r *recordingAudit) Log(e audit.Entry) error {
	r.entries = append(r.entries, e)
	return nil
}

func (r *recordingAudit) Close() error { return nil }

var reasonInputs = []string{
	"", "device:write", `say "hi"`, `back\slash`, "tab\tnl\n", "\x00\x7f",
	"héllo 日本", "\u2028", "bad \xff utf8", "emoji \U0001F600",
}

func TestEvaluateReasonText(t *testing.T) {
	cases := []struct {
		name   string
		engine func() *Engine
		req    Request
		want   string
	}{
		{"default deny", func() *Engine { return NewEngine(true, nil) },
			Request{Action: `x"y`}, `no rule for action "x\"y", default deny`},
		{"default deny unicode", func() *Engine { return NewEngine(true, nil) },
			Request{Action: "日本\n\xff"}, `no rule for action "日本\n\xff", default deny`},
		{"default allow", func() *Engine { return NewEngine(false, nil) },
			Request{Action: "a"}, "no rule, default allow"},
		{"capability mismatch", func() *Engine {
			e := NewEngine(true, nil)
			_ = e.AddRule(Rule{Action: "a", Verdict: VerdictAllow, Capability: "device:write"})
			return e
		}, Request{Action: "a", Capability: "dev\u2028\"x\""}, `capability mismatch: need "device:write", have "dev\u2028\"x\""`},
		{"capability mismatch empty", func() *Engine {
			e := NewEngine(true, nil)
			_ = e.AddRule(Rule{Action: "a", Verdict: VerdictAllow, Capability: "c"})
			return e
		}, Request{Action: "a"}, `capability mismatch: need "c", have ""`},
		{"allowed by rule", func() *Engine {
			e := NewEngine(true, nil)
			_ = e.AddRule(Rule{Action: "a", Verdict: VerdictAllow, Capability: "c"})
			return e
		}, Request{Action: "a", Capability: "c"}, "allowed by rule"},
		{"denied by rule", func() *Engine {
			e := NewEngine(true, nil)
			_ = e.AddRule(Rule{Action: "a", Verdict: VerdictDeny, Description: `100% "blocked" %s`})
			return e
		}, Request{Action: "a"}, `denied by rule: 100% "blocked" %s`},
		{"denied by rule empty description", func() *Engine {
			e := NewEngine(true, nil)
			_ = e.AddRule(Rule{Action: "a", Verdict: VerdictDeny})
			return e
		}, Request{Action: "a"}, "denied by rule: "},
		{"confirm", func() *Engine {
			e := NewEngine(true, nil)
			_ = e.AddRule(Rule{Action: "a", Verdict: VerdictConfirm})
			return e
		}, Request{Action: "a"}, "requires operator confirmation"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := tc.engine()
			rec := &recordingAudit{}
			e.audit = rec
			got := e.Evaluate(tc.req)
			if got.Reason != tc.want {
				t.Fatalf("reason:\n got %q\nwant %q", got.Reason, tc.want)
			}
			if len(rec.entries) != 1 || rec.entries[0].Result != tc.want {
				t.Fatalf("audit result: got %+v, want %q", rec.entries, tc.want)
			}
		})
	}
}

// TestEvaluateReasonMatchesSprintf checks the deny reasons against the
// fmt.Sprintf formats they were originally built with.
func TestEvaluateReasonMatchesSprintf(t *testing.T) {
	for _, a := range reasonInputs {
		for _, b := range reasonInputs {
			e := NewEngine(true, nil)
			if got, want := e.Evaluate(Request{Action: a}).Reason,
				fmt.Sprintf("no rule for action %q, default deny", a); got != want {
				t.Fatalf("default deny %q: got %q, want %q", a, got, want)
			}
			_ = e.AddRule(Rule{Action: "allow", Verdict: VerdictAllow, Capability: a + "x"})
			if got, want := e.Evaluate(Request{Action: "allow", Capability: b}).Reason,
				fmt.Sprintf("capability mismatch: need %q, have %q", a+"x", b); got != want {
				t.Fatalf("mismatch %q/%q: got %q, want %q", a, b, got, want)
			}
			_ = e.AddRule(Rule{Action: "deny", Verdict: VerdictDeny, Description: a + b})
			if got, want := e.Evaluate(Request{Action: "deny"}).Reason,
				fmt.Sprintf("denied by rule: %s", a+b); got != want {
				t.Fatalf("deny %q: got %q, want %q", a+b, got, want)
			}
		}
	}
}

func BenchmarkPolicyEvaluate(b *testing.B) {
	e := NewEngine(true, nil)
	e.LoadSafeDefaults()
	_ = e.AddRule(Rule{Action: "debug:dump", Verdict: VerdictDeny, Description: "debug disabled in production"})
	cases := []struct {
		name string
		req  Request
	}{
		{"allow", Request{Source: "eni.min", Action: "device:write", Capability: "device:write", RequestID: "req-1"}},
		{"deny-capability", Request{Source: "eni.min", Action: "device:write", Capability: "ui:control", RequestID: "req-1"}},
		{"deny-rule", Request{Source: "eni.min", Action: "debug:dump", RequestID: "req-1"}},
		{"default-deny", Request{Source: "eni.min", Action: "unknown:action", RequestID: "req-1"}},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = e.Evaluate(tc.req)
			}
		})
	}
}
