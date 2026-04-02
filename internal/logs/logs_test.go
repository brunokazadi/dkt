package logs_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/brunokazadi/dkt/internal/logs"
)

// ---------------------------------------------------------------------------
// Parser tests
// ---------------------------------------------------------------------------

func TestParser_JSON(t *testing.T) {
	p := logs.NewParser()
	line := `{"level":"error","msg":"connection refused","ts":"2024-06-15T10:30:45Z","host":"db-1"}`

	e := p.Parse(line, "stderr")

	if e.Level != logs.LevelError {
		t.Errorf("level: want ERROR, got %s", e.Level)
	}
	if e.Message != "connection refused" {
		t.Errorf("msg: want 'connection refused', got %q", e.Message)
	}
	if e.Timestamp.IsZero() {
		t.Error("timestamp should be parsed")
	}
	if e.Fields["host"] != "db-1" {
		t.Errorf("field host: want db-1, got %q", e.Fields["host"])
	}
	if p.DetectedFormat() != logs.FormatJSON {
		t.Errorf("format: want JSON, got %d", p.DetectedFormat())
	}
}

func TestParser_JSON_ZapStyle(t *testing.T) {
	p := logs.NewParser()
	line := `{"level":"info","ts":1718444400,"caller":"server/main.go:42","msg":"server started","port":8080}`

	e := p.Parse(line, "stdout")

	if e.Level != logs.LevelInfo {
		t.Errorf("level: want INFO, got %s", e.Level)
	}
	if e.Message != "server started" {
		t.Errorf("msg: want 'server started', got %q", e.Message)
	}
}

func TestParser_Logfmt(t *testing.T) {
	p := logs.NewParser()
	line := `ts=2024-06-15T10:30:45Z level=warn msg="disk usage high" percent=92 host=web-3`

	e := p.Parse(line, "stderr")

	if e.Level != logs.LevelWarn {
		t.Errorf("level: want WARN, got %s", e.Level)
	}
	if e.Message != "disk usage high" {
		t.Errorf("msg: want 'disk usage high', got %q", e.Message)
	}
	if e.Fields["percent"] != "92" {
		t.Errorf("field percent: want 92, got %q", e.Fields["percent"])
	}
}

func TestParser_Common(t *testing.T) {
	tests := []struct {
		name  string
		line  string
		level logs.Level
		msg   string
	}{
		{
			name:  "bracket level",
			line:  "2024-06-15 10:30:45 [ERROR] Connection timeout after 30s",
			level: logs.LevelError,
			msg:   "Connection timeout after 30s",
		},
		{
			name:  "ISO timestamp",
			line:  "2024-06-15T10:30:45Z INFO Server listening on :8080",
			level: logs.LevelInfo,
			msg:   "Server listening on :8080",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := logs.NewParser()
			e := p.Parse(tt.line, "stdout")

			if e.Level != tt.level {
				t.Errorf("level: want %s, got %s", tt.level, e.Level)
			}
			if e.Message != tt.msg {
				t.Errorf("msg: want %q, got %q", tt.msg, e.Message)
			}
		})
	}
}

func TestParser_Plain(t *testing.T) {
	p := logs.NewParser()
	line := "Starting application..."

	e := p.Parse(line, "stdout")

	if e.Message != line {
		t.Errorf("msg: want %q, got %q", line, e.Message)
	}
	// Plain text should still detect level from keywords.
	errLine := "ERROR: failed to connect"
	e2 := p.Parse(errLine, "stderr")
	if e2.Level != logs.LevelError {
		t.Errorf("level: want ERROR, got %s", e2.Level)
	}
}

func TestParser_DockerHeader(t *testing.T) {
	p := logs.NewParser()
	// Simulate Docker multiplex header (stdout = 0x01).
	raw := "\x01\x00\x00\x00\x00\x00\x00\x1bHello from Docker stdout"

	e := p.Parse(raw, "stdout")

	if !strings.Contains(e.Message, "Hello from Docker stdout") {
		t.Errorf("should strip Docker header, got %q", e.Message)
	}
}

func TestParser_EmptyLine(t *testing.T) {
	p := logs.NewParser()
	e := p.Parse("", "stdout")
	if e.Message != "" {
		t.Errorf("empty line should produce empty message, got %q", e.Message)
	}
}

// ---------------------------------------------------------------------------
// Filter tests
// ---------------------------------------------------------------------------

func makeEntries() []logs.Entry {
	base := time.Date(2024, 6, 15, 10, 0, 0, 0, time.UTC)
	return []logs.Entry{
		{Level: logs.LevelDebug, Message: "initializing module", Timestamp: base},
		{Level: logs.LevelInfo, Message: "server started on port 8080", Timestamp: base.Add(1 * time.Second)},
		{Level: logs.LevelInfo, Message: "request received GET /api/users", Timestamp: base.Add(2 * time.Second)},
		{Level: logs.LevelWarn, Message: "slow query detected: 2.3s", Timestamp: base.Add(3 * time.Second)},
		{Level: logs.LevelError, Message: "connection refused to database", Timestamp: base.Add(4 * time.Second)},
		{Level: logs.LevelInfo, Message: "retry succeeded", Timestamp: base.Add(5 * time.Second)},
		{Level: logs.LevelFatal, Message: "out of memory", Timestamp: base.Add(6 * time.Second)},
	}
}

func TestFilter_MinLevel(t *testing.T) {
	entries := makeEntries()

	tests := []struct {
		level logs.Level
		want  int
	}{
		{logs.LevelDebug, 7},  // all pass
		{logs.LevelInfo, 6},   // skip debug
		{logs.LevelWarn, 3},   // warn, error, fatal
		{logs.LevelError, 2},  // error, fatal
		{logs.LevelFatal, 1},  // fatal only
	}

	for _, tt := range tests {
		t.Run(string(tt.level), func(t *testing.T) {
			result, err := logs.FilterEntries(entries, logs.Filter{MinLevel: tt.level})
			if err != nil {
				t.Fatal(err)
			}
			if len(result) != tt.want {
				t.Errorf("MinLevel=%s: want %d entries, got %d", tt.level, tt.want, len(result))
			}
		})
	}
}

func TestFilter_Grep(t *testing.T) {
	entries := makeEntries()

	result, err := logs.FilterEntries(entries, logs.Filter{Grep: "database"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 1 {
		t.Fatalf("want 1 match for 'database', got %d", len(result))
	}
	if result[0].Level != logs.LevelError {
		t.Errorf("matched entry should be ERROR, got %s", result[0].Level)
	}
}

func TestFilter_GrepCaseInsensitive(t *testing.T) {
	entries := makeEntries()

	result, err := logs.FilterEntries(entries, logs.Filter{Grep: "GET", CaseSensitive: false})
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 1 {
		t.Fatalf("want 1 match for 'GET', got %d", len(result))
	}
}

func TestFilter_GrepCaseSensitive(t *testing.T) {
	entries := makeEntries()

	result, err := logs.FilterEntries(entries, logs.Filter{Grep: "GET", CaseSensitive: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 1 {
		t.Fatalf("want 1 match for case-sensitive 'GET', got %d", len(result))
	}

	result2, _ := logs.FilterEntries(entries, logs.Filter{Grep: "get", CaseSensitive: true})
	if len(result2) != 0 {
		t.Fatalf("case-sensitive 'get' should match 0 entries, got %d", len(result2))
	}
}

func TestFilter_TimeRange(t *testing.T) {
	entries := makeEntries()
	base := time.Date(2024, 6, 15, 10, 0, 0, 0, time.UTC)

	result, err := logs.FilterEntries(entries, logs.Filter{
		Since: base.Add(2 * time.Second),
		Until: base.Add(4 * time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	// Should include entries at 2s, 3s, 4s.
	if len(result) != 3 {
		t.Errorf("want 3 entries in time range, got %d", len(result))
	}
}

func TestFilter_Combined(t *testing.T) {
	entries := makeEntries()

	result, err := logs.FilterEntries(entries, logs.Filter{
		MinLevel: logs.LevelWarn,
		Grep:     "connection",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 1 {
		t.Fatalf("want 1 entry (WARN+ AND 'connection'), got %d", len(result))
	}
	if result[0].Message != "connection refused to database" {
		t.Errorf("wrong entry: %q", result[0].Message)
	}
}

func TestSearchWithContext(t *testing.T) {
	entries := makeEntries()

	result, err := logs.SearchWithContext(entries, logs.Filter{Grep: "slow query"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	// Match is at index 3. Context=1 means indices 2,3,4.
	if len(result) != 3 {
		t.Fatalf("want 3 entries (match + 1 context each side), got %d", len(result))
	}
}

func TestSearchWithContext_NoMatch(t *testing.T) {
	entries := makeEntries()

	result, err := logs.SearchWithContext(entries, logs.Filter{Grep: "nonexistent"}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 0 {
		t.Errorf("want 0 for no match, got %d", len(result))
	}
}

// ---------------------------------------------------------------------------
// Formatter tests
// ---------------------------------------------------------------------------

func TestTextFormatter(t *testing.T) {
	f := logs.NewFormatter("text")
	var buf bytes.Buffer

	e := logs.Entry{
		Timestamp: time.Date(2024, 6, 15, 10, 30, 45, 0, time.UTC),
		Level:     logs.LevelError,
		Message:   "connection refused",
	}

	if err := f.Write(&buf, e); err != nil {
		t.Fatal(err)
	}

	out := buf.String()
	if !strings.Contains(out, "10:30:45") {
		t.Errorf("should contain timestamp, got %q", out)
	}
	if !strings.Contains(out, "connection refused") {
		t.Errorf("should contain message, got %q", out)
	}
}

func TestJSONFormatter(t *testing.T) {
	f := logs.NewFormatter("json")
	var buf bytes.Buffer

	e := logs.Entry{
		Level:   logs.LevelInfo,
		Message: "server started",
		Stream:  "stdout",
	}

	if err := f.Write(&buf, e); err != nil {
		t.Fatal(err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	if parsed["message"] != "server started" {
		t.Errorf("message: want 'server started', got %v", parsed["message"])
	}
}

func TestCSVFormatter(t *testing.T) {
	f := logs.NewFormatter("csv")
	var buf bytes.Buffer

	entries := []logs.Entry{
		{Level: logs.LevelInfo, Message: "line 1", Stream: "stdout"},
		{Level: logs.LevelError, Message: "line 2", Stream: "stderr"},
	}

	for _, e := range entries {
		if err := f.Write(&buf, e); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Flush(&buf); err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 3 { // header + 2 rows
		t.Fatalf("want 3 CSV lines, got %d: %v", len(lines), lines)
	}
	if !strings.HasPrefix(lines[0], "timestamp,") {
		t.Errorf("first line should be header, got %q", lines[0])
	}
}
