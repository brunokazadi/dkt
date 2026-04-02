// Package ui provides consistent terminal output formatting for dkt.
// It supports three output modes: text (human-friendly), json (machine-readable),
// and table (columnar). The active mode is set once via SetFormat and
// all rendering functions respect it.
package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/fatih/color"
)

// Format represents an output mode.
type Format string

const (
	FormatText  Format = "text"
	FormatJSON  Format = "json"
	FormatTable Format = "table"
)

// activeFormat is the current output mode. Default is text.
var activeFormat = FormatText

// out is the writer for all output. Default is stdout.
var out io.Writer = os.Stdout

// SetFormat sets the global output format.
func SetFormat(f string) {
	switch strings.ToLower(f) {
	case "json":
		activeFormat = FormatJSON
	case "table":
		activeFormat = FormatTable
	default:
		activeFormat = FormatText
	}
}

// SetWriter overrides the output writer (useful for testing).
func SetWriter(w io.Writer) {
	out = w
}

// GetFormat returns the current output format.
func GetFormat() Format {
	return activeFormat
}

// IsJSON returns true if output is in JSON mode.
func IsJSON() bool {
	return activeFormat == FormatJSON
}

// ---------------------------------------------------------------------------
// Semantic output helpers
// ---------------------------------------------------------------------------

// Success prints a green check-marked message.
func Success(msg string, args ...any) {
	if IsJSON() {
		return
	}
	g := color.New(color.FgGreen).SprintFunc()
	fmt.Fprintf(out, "%s %s\n", g("✓"), fmt.Sprintf(msg, args...))
}

// Warn prints a yellow warning message.
func Warn(msg string, args ...any) {
	if IsJSON() {
		return
	}
	y := color.New(color.FgYellow).SprintFunc()
	fmt.Fprintf(out, "%s %s\n", y("⚠"), fmt.Sprintf(msg, args...))
}

// Fail prints a red error message.
func Fail(msg string, args ...any) {
	if IsJSON() {
		return
	}
	r := color.New(color.FgRed).SprintFunc()
	fmt.Fprintf(out, "%s %s\n", r("✗"), fmt.Sprintf(msg, args...))
}

// Info prints a blue info message.
func Info(msg string, args ...any) {
	if IsJSON() {
		return
	}
	b := color.New(color.FgCyan).SprintFunc()
	fmt.Fprintf(out, "%s %s\n", b("ℹ"), fmt.Sprintf(msg, args...))
}

// Bold prints bold text.
func Bold(msg string, args ...any) {
	if IsJSON() {
		return
	}
	b := color.New(color.Bold).SprintFunc()
	fmt.Fprintf(out, "%s\n", b(fmt.Sprintf(msg, args...)))
}

// Plain prints unformatted text.
func Plain(msg string, args ...any) {
	if IsJSON() {
		return
	}
	fmt.Fprintf(out, "%s\n", fmt.Sprintf(msg, args...))
}

// Blank prints an empty line.
func Blank() {
	if IsJSON() {
		return
	}
	fmt.Fprintln(out)
}

// JSON marshals any value and prints it. Used for --output json.
func JSON(v any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// ---------------------------------------------------------------------------
// Table
// ---------------------------------------------------------------------------

// Table prints a simple columnar table with headers and rows.
func Table(headers []string, rows [][]string) {
	if len(rows) == 0 {
		Plain("(no results)")
		return
	}

	// Calculate column widths.
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = len(h)
	}
	for _, row := range rows {
		for i, cell := range row {
			if i < len(widths) && len(cell) > widths[i] {
				widths[i] = len(cell)
			}
		}
	}

	// Build format string.
	fmtParts := make([]string, len(widths))
	for i, w := range widths {
		fmtParts[i] = fmt.Sprintf("%%-%ds", w)
	}
	line := strings.Join(fmtParts, "  ")

	// Header.
	headerRow := make([]any, len(headers))
	for i, h := range headers {
		headerRow[i] = strings.ToUpper(h)
	}
	bold := color.New(color.Bold).SprintfFunc()
	fmt.Fprintln(out, bold(line, headerRow...))

	// Rows.
	for _, row := range rows {
		cells := make([]any, len(widths))
		for i := range widths {
			if i < len(row) {
				cells[i] = row[i]
			} else {
				cells[i] = ""
			}
		}
		fmt.Fprintf(out, line+"\n", cells...)
	}
}

// ---------------------------------------------------------------------------
// Key-value pairs (used by inspect, env show, etc.)
// ---------------------------------------------------------------------------

// KV prints a key-value pair with consistent alignment.
func KV(key, value string) {
	if IsJSON() {
		return
	}
	label := color.New(color.Bold).SprintFunc()
	fmt.Fprintf(out, "  %-20s %s\n", label(key+":"), value)
}

// Section prints a section header.
func Section(title string) {
	if IsJSON() {
		return
	}
	fmt.Fprintln(out)
	color.New(color.Bold, color.Underline).Fprintf(out, "%s\n", title)
}
