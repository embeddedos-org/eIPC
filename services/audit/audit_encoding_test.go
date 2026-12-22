// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package audit

import (
	"bytes"
	"encoding/json"
	"io"
	"testing"
)

// recordingWriter keeps a copy of every Write call.
type recordingWriter struct {
	writes [][]byte
}

func (w *recordingWriter) Write(p []byte) (int, error) {
	w.writes = append(w.writes, append([]byte(nil), p...))
	return len(p), nil
}

func (w *recordingWriter) Close() error { return nil }

type discardWriteCloser struct{ io.Writer }

func (discardWriteCloser) Close() error { return nil }

var encodingCases = []Entry{
	{Timestamp: "2026-01-02T03:04:05.123456789Z", RequestID: "req-1", Source: "eni.min", Target: "eai.agent", Action: "intent", Decision: "delivered", Result: "ok"},
	{Timestamp: "t", RequestID: "<script>&amp;</script>", Source: "a>b", Target: "a&b", Action: "x<y", Decision: "deny", Result: `quote " backslash \ slash /`},
	{Timestamp: "t", Source: "héllo 日本 \U0001F600", Result: "line\u2028sep\u2029para"},
	{Timestamp: "t", Source: "ctl\x00\x01\t\n\r\x7f", Result: "bad utf8 \xff\xfe end"},
	{},
}

func TestFileLogger_EncodingMatchesMarshal(t *testing.T) {
	for i, e := range encodingCases {
		w := &recordingWriter{}
		l := &FileLogger{writer: w}
		entry := e
		if entry.Timestamp == "" {
			entry.Timestamp = "fixed"
		}
		if err := l.Log(entry); err != nil {
			t.Fatalf("case %d: Log: %v", i, err)
		}
		want, err := json.Marshal(entry)
		if err != nil {
			t.Fatalf("case %d: Marshal: %v", i, err)
		}
		want = append(want, '\n')
		if len(w.writes) != 1 {
			t.Fatalf("case %d: expected exactly one Write, got %d", i, len(w.writes))
		}
		if !bytes.Equal(w.writes[0], want) {
			t.Fatalf("case %d:\n got %q\nwant %q", i, w.writes[0], want)
		}
	}
}

func TestFileLogger_EncodingGolden(t *testing.T) {
	w := &recordingWriter{}
	l := &FileLogger{writer: w}
	if err := l.Log(Entry{Timestamp: "t", Source: "<&>", Target: "日本", Result: "a\u2028b\xff"}); err != nil {
		t.Fatal(err)
	}
	want := `{"timestamp":"t","request_id":"","source":"\u003c\u0026\u003e","target":"日本","action":"","decision":"","result":"a\u2028b\ufffd"}` + "\n"
	if len(w.writes) != 1 || string(w.writes[0]) != want {
		t.Fatalf("got %q\nwant %q", w.writes, want)
	}
}

func BenchmarkFileLoggerLog(b *testing.B) {
	l := &FileLogger{writer: discardWriteCloser{io.Discard}}
	entry := Entry{
		Timestamp: "2026-01-02T03:04:05.123456789Z",
		RequestID: "req-0123456789abcdef",
		Source:    "eni.min",
		Target:    "eai.agent",
		Action:    "intent",
		Decision:  "delivered",
		Result:    "ok",
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := l.Log(entry); err != nil {
			b.Fatal(err)
		}
	}
}
