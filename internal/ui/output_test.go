package ui_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/brunokazadi/dkt/internal/ui"
)

func captureOutput(fn func()) string {
	var buf bytes.Buffer
	ui.SetWriter(&buf)
	fn()
	return buf.String()
}

func TestSetFormat(t *testing.T) {
	tests := []struct {
		input string
		want  ui.Format
	}{
		{"json", ui.FormatJSON},
		{"JSON", ui.FormatJSON},
		{"table", ui.FormatTable},
		{"text", ui.FormatText},
		{"", ui.FormatText},
		{"invalid", ui.FormatText},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			ui.SetFormat(tt.input)
			if ui.GetFormat() != tt.want {
				t.Errorf("SetFormat(%q): got %q, want %q", tt.input, ui.GetFormat(), tt.want)
			}
		})
	}
	// Reset for subsequent tests.
	ui.SetFormat("text")
}

func TestSuccess(t *testing.T) {
	out := captureOutput(func() {
		ui.SetFormat("text")
		ui.Success("container %s started", "abc123")
	})
	if !strings.Contains(out, "container abc123 started") {
		t.Errorf("expected success message, got %q", out)
	}
}

func TestFail(t *testing.T) {
	out := captureOutput(func() {
		ui.SetFormat("text")
		ui.Fail("connection refused")
	})
	if !strings.Contains(out, "connection refused") {
		t.Errorf("expected fail message, got %q", out)
	}
}

func TestJSONMode_SuppressesTextOutput(t *testing.T) {
	out := captureOutput(func() {
		ui.SetFormat("json")
		ui.Success("this should not appear")
		ui.Fail("this should not appear")
		ui.Warn("this should not appear")
		ui.Info("this should not appear")
		ui.Bold("this should not appear")
		ui.Plain("this should not appear")
		ui.Blank()
		ui.KV("key", "value")
		ui.Section("section")
	})
	if out != "" {
		t.Errorf("JSON mode should suppress text output, got %q", out)
	}
	// Reset.
	ui.SetFormat("text")
}

func TestJSON(t *testing.T) {
	data := map[string]string{"id": "abc", "status": "running"}

	out := captureOutput(func() {
		_ = ui.JSON(data)
	})

	var parsed map[string]string
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("JSON output is not valid JSON: %v\noutput: %s", err, out)
	}
	if parsed["id"] != "abc" {
		t.Errorf("expected id=abc, got %q", parsed["id"])
	}
}

func TestTable(t *testing.T) {
	out := captureOutput(func() {
		ui.SetFormat("text")
		ui.Table(
			[]string{"ID", "Name", "State"},
			[][]string{
				{"abc123", "web", "running"},
				{"def456", "db", "exited"},
			},
		)
	})

	if !strings.Contains(out, "ID") {
		t.Error("table missing header")
	}
	if !strings.Contains(out, "abc123") {
		t.Error("table missing first row")
	}
	if !strings.Contains(out, "def456") {
		t.Error("table missing second row")
	}
}

func TestTable_Empty(t *testing.T) {
	out := captureOutput(func() {
		ui.SetFormat("text")
		ui.Table([]string{"ID", "Name"}, nil)
	})
	if !strings.Contains(out, "(no results)") {
		t.Errorf("empty table should show no results, got %q", out)
	}
}

func TestKV(t *testing.T) {
	out := captureOutput(func() {
		ui.SetFormat("text")
		ui.KV("Image", "nginx:latest")
	})
	if !strings.Contains(out, "Image") || !strings.Contains(out, "nginx:latest") {
		t.Errorf("KV output missing key or value: %q", out)
	}
}
