package logs

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/fatih/color"
)

// Formatter writes log entries in a specific output format.
type Formatter interface {
	Write(w io.Writer, entry Entry) error
	Flush(w io.Writer) error
}

// NewFormatter creates a Formatter for the given format name.
func NewFormatter(format string) Formatter {
	switch strings.ToLower(format) {
	case "json":
		return &jsonFormatter{}
	case "csv":
		return &csvFormatter{}
	default:
		return &textFormatter{}
	}
}

// ---------------------------------------------------------------------------
// Text formatter (human-friendly, with color)
// ---------------------------------------------------------------------------

type textFormatter struct{}

func (f *textFormatter) Write(w io.Writer, e Entry) error {
	var prefix string
	if !e.Timestamp.IsZero() {
		prefix = e.Timestamp.Format("15:04:05.000") + " "
	}

	levelStr := formatLevel(e.Level)
	_, err := fmt.Fprintf(w, "%s%s %s\n", prefix, levelStr, e.Message)
	return err
}

func (f *textFormatter) Flush(_ io.Writer) error { return nil }

func formatLevel(l Level) string {
	padded := fmt.Sprintf("%-5s", string(l))
	switch l {
	case LevelDebug:
		return color.New(color.FgHiBlack).Sprint(padded)
	case LevelInfo:
		return color.New(color.FgCyan).Sprint(padded)
	case LevelWarn:
		return color.New(color.FgYellow).Sprint(padded)
	case LevelError:
		return color.New(color.FgRed).Sprint(padded)
	case LevelFatal:
		return color.New(color.FgRed, color.Bold).Sprint(padded)
	default:
		return padded
	}
}

// ---------------------------------------------------------------------------
// JSON formatter (one JSON object per line)
// ---------------------------------------------------------------------------

type jsonFormatter struct{}

func (f *jsonFormatter) Write(w io.Writer, e Entry) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(e)
}

func (f *jsonFormatter) Flush(_ io.Writer) error { return nil }

// ---------------------------------------------------------------------------
// CSV formatter
// ---------------------------------------------------------------------------

type csvFormatter struct {
	wroteHeader bool
	cw          *csv.Writer
}

func (f *csvFormatter) Write(w io.Writer, e Entry) error {
	if f.cw == nil {
		f.cw = csv.NewWriter(w)
	}
	if !f.wroteHeader {
		f.wroteHeader = true
		if err := f.cw.Write([]string{"timestamp", "level", "stream", "message"}); err != nil {
			return err
		}
	}

	ts := ""
	if !e.Timestamp.IsZero() {
		ts = e.Timestamp.Format("2006-01-02T15:04:05.000Z07:00")
	}

	return f.cw.Write([]string{ts, string(e.Level), e.Stream, e.Message})
}

func (f *csvFormatter) Flush(_ io.Writer) error {
	if f.cw != nil {
		f.cw.Flush()
		return f.cw.Error()
	}
	return nil
}
