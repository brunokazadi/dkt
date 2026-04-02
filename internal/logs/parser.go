package logs

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Parser converts raw log lines into structured Entry values.
// It auto-detects the log format on the first few lines and applies
// the matching strategy for the rest of the stream.
type Parser struct {
	format Format
	// detected is true once we've locked onto a format.
	detected bool
	// sampleCount tracks how many lines we've seen during detection.
	sampleCount int
}

// Format describes the detected log format.
type Format int

const (
	FormatUnknown Format = iota
	FormatJSON           // {"level":"info","msg":"...","ts":"..."}
	FormatLogfmt         // level=info msg="..." ts=2024-01-01
	FormatCommon         // 2024-01-01 12:00:00 [INFO] message
	FormatPlain          // unstructured text
)

// NewParser creates a new log parser.
func NewParser() *Parser {
	return &Parser{}
}

// Parse converts a raw log line into a structured Entry.
// The stream argument should be "stdout" or "stderr".
func (p *Parser) Parse(raw string, stream string) Entry {
	entry := Entry{
		Raw:    raw,
		Stream: stream,
		Level:  LevelUnknown,
	}

	// Strip Docker multiplex header (8 bytes) if present.
	line := stripDockerHeader(raw)
	entry.Message = line

	// Auto-detect format from the first few lines.
	if !p.detected {
		p.sampleCount++
		p.format = detectFormat(line)
		if p.sampleCount >= 3 || p.format != FormatUnknown {
			p.detected = true
		}
	}

	switch p.format {
	case FormatJSON:
		p.parseJSON(line, &entry)
	case FormatLogfmt:
		p.parseLogfmt(line, &entry)
	case FormatCommon:
		p.parseCommon(line, &entry)
	default:
		p.parsePlain(line, &entry)
	}

	return entry
}

// DetectedFormat returns the format the parser locked onto.
func (p *Parser) DetectedFormat() Format {
	return p.format
}

func (p *Parser) String() string {
	switch p.format {
	case FormatJSON:
		return "json"
	case FormatLogfmt:
		return "logfmt"
	case FormatCommon:
		return "common"
	default:
		return "plain"
	}
}

// ---------------------------------------------------------------------------
// Format detection
// ---------------------------------------------------------------------------

func detectFormat(line string) Format {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) == 0 {
		return FormatUnknown
	}

	// JSON: starts with {
	if trimmed[0] == '{' {
		var m map[string]any
		if json.Unmarshal([]byte(trimmed), &m) == nil {
			return FormatJSON
		}
	}

	// Logfmt: contains key=value pairs.
	if logfmtPattern.MatchString(trimmed) {
		return FormatLogfmt
	}

	// Common log format: timestamp [LEVEL] message.
	if commonPattern.MatchString(trimmed) {
		return FormatCommon
	}

	return FormatPlain
}

// Patterns for format detection.
var (
	// logfmt: at least 2 key=value pairs.
	logfmtPattern = regexp.MustCompile(`(?i)\b(level|msg|time|ts|err)\s*=`)

	// common: timestamp followed by bracketed level.
	// Examples:
	//   2024-01-15 10:30:45 [INFO] Server started
	//   2024-01-15T10:30:45Z INFO Server started
	//   [2024-01-15 10:30:45] ERROR Connection failed
	commonPattern = regexp.MustCompile(
		`^[\[\s]*\d{4}[-/]\d{2}[-/]\d{2}[\sT]\d{2}:\d{2}:\d{2}` +
			`|^\[?(DEBUG|INFO|WARN|WARNING|ERROR|FATAL|TRACE)\]?\s`)
)

// ---------------------------------------------------------------------------
// JSON parser
// ---------------------------------------------------------------------------

func (p *Parser) parseJSON(line string, entry *Entry) {
	var m map[string]any
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		// Fall back to plain parsing if JSON fails.
		p.parsePlain(line, entry)
		return
	}

	entry.Fields = make(map[string]string)
	for k, v := range m {
		entry.Fields[k] = stringify(v)
	}

	// Extract well-known fields.
	entry.Level = extractLevel(m)
	entry.Message = extractMessage(m)
	entry.Timestamp = extractTimestamp(m)
}

func extractLevel(m map[string]any) Level {
	for _, key := range []string{"level", "severity", "loglevel", "lvl", "log.level"} {
		if v, ok := m[key]; ok {
			return parseLevel(stringify(v))
		}
	}
	return LevelUnknown
}

func extractMessage(m map[string]any) string {
	for _, key := range []string{"msg", "message", "text", "log"} {
		if v, ok := m[key]; ok {
			return stringify(v)
		}
	}
	return ""
}

func extractTimestamp(m map[string]any) time.Time {
	for _, key := range []string{"ts", "time", "timestamp", "@timestamp", "t", "date"} {
		if v, ok := m[key]; ok {
			s := stringify(v)
			if t, err := parseTimestamp(s); err == nil {
				return t
			}
		}
	}
	return time.Time{}
}

// ---------------------------------------------------------------------------
// Logfmt parser
// ---------------------------------------------------------------------------

// logfmtKV matches key=value or key="quoted value".
var logfmtKV = regexp.MustCompile(`(\w[\w.]*)\s*=\s*(?:"([^"]*)"|([\S]+))`)

func (p *Parser) parseLogfmt(line string, entry *Entry) {
	matches := logfmtKV.FindAllStringSubmatch(line, -1)
	if len(matches) == 0 {
		p.parsePlain(line, entry)
		return
	}

	entry.Fields = make(map[string]string)
	for _, m := range matches {
		key := m[1]
		val := m[2] // quoted value
		if val == "" {
			val = m[3] // unquoted value
		}
		entry.Fields[key] = val
	}

	// Extract well-known fields.
	if v, ok := entry.Fields["level"]; ok {
		entry.Level = parseLevel(v)
	} else if v, ok := entry.Fields["lvl"]; ok {
		entry.Level = parseLevel(v)
	}

	if v, ok := entry.Fields["msg"]; ok {
		entry.Message = v
	} else if v, ok := entry.Fields["message"]; ok {
		entry.Message = v
	}

	for _, key := range []string{"ts", "time", "timestamp"} {
		if v, ok := entry.Fields[key]; ok {
			if t, err := parseTimestamp(v); err == nil {
				entry.Timestamp = t
				break
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Common format parser
// ---------------------------------------------------------------------------

// commonRe matches: optional [ timestamp ] optional [LEVEL] message
var commonRe = regexp.MustCompile(
	`^\[?(\d{4}[-/]\d{2}[-/]\d{2}[\sT]\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?)\]?\s*` +
		`[\[\s]*(DEBUG|INFO|WARN|WARNING|ERROR|FATAL|TRACE)[\]\s]+(.*)$`)

func (p *Parser) parseCommon(line string, entry *Entry) {
	m := commonRe.FindStringSubmatch(line)
	if m == nil {
		// Try level-first format: [ERROR] 2024-01-15 message
		p.parsePlain(line, entry)
		return
	}

	if t, err := parseTimestamp(m[1]); err == nil {
		entry.Timestamp = t
	}
	entry.Level = parseLevel(m[2])
	entry.Message = strings.TrimSpace(m[3])
}

// ---------------------------------------------------------------------------
// Plain text fallback
// ---------------------------------------------------------------------------

func (p *Parser) parsePlain(line string, entry *Entry) {
	entry.Message = line
	entry.Level = detectLevelFromText(line)
}

// ---------------------------------------------------------------------------
// Shared helpers
// ---------------------------------------------------------------------------

// parseLevel normalizes a level string to a Level constant.
func parseLevel(s string) Level {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "DEBUG", "TRACE", "DBG":
		return LevelDebug
	case "INFO", "INF", "INFORMATION":
		return LevelInfo
	case "WARN", "WARNING", "WRN":
		return LevelWarn
	case "ERROR", "ERR":
		return LevelError
	case "FATAL", "CRITICAL", "FTL", "PANIC", "DPanic":
		return LevelFatal
	default:
		return LevelUnknown
	}
}

// detectLevelFromText scans a plain text line for level keywords.
func detectLevelFromText(line string) Level {
	lower := strings.ToLower(line)
	switch {
	case strings.Contains(lower, "fatal") || strings.Contains(lower, "panic"):
		return LevelFatal
	case strings.Contains(lower, "error"):
		return LevelError
	case strings.Contains(lower, "warn"):
		return LevelWarn
	case strings.Contains(lower, "info"):
		return LevelInfo
	case strings.Contains(lower, "debug") || strings.Contains(lower, "trace"):
		return LevelDebug
	default:
		return LevelUnknown
	}
}

// levelSeverity returns a numeric severity for ordering.
func levelSeverity(l Level) int {
	switch l {
	case LevelDebug:
		return 0
	case LevelInfo:
		return 1
	case LevelWarn:
		return 2
	case LevelError:
		return 3
	case LevelFatal:
		return 4
	default:
		return -1 // unknown always passes
	}
}

// parseTimestamp tries multiple common timestamp formats.
func parseTimestamp(s string) (time.Time, error) {
	formats := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04:05.000",
		"2006/01/02 15:04:05",
		"Jan 2 15:04:05",
		"02/Jan/2006:15:04:05 -0700",
	}

	s = strings.TrimSpace(s)
	for _, f := range formats {
		if t, err := time.Parse(f, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, &time.ParseError{}
}

func stringify(v any) string {
	switch val := v.(type) {
	case string:
		return val
	case float64:
		// Could be a unix timestamp.
		if val > 1e9 && val < 2e10 {
			return time.Unix(int64(val), 0).Format(time.RFC3339)
		}
		// Format as integer if there's no fractional part.
		if val == float64(int64(val)) {
			return fmt.Sprintf("%d", int64(val))
		}
		return fmt.Sprintf("%g", val)
	case bool:
		if val {
			return "true"
		}
		return "false"
	case nil:
		return ""
	default:
		b, _ := json.Marshal(val)
		return string(b)
	}
}

// stripDockerHeader removes the 8-byte Docker multiplexed stream header.
func stripDockerHeader(s string) string {
	if len(s) > 8 && (s[0] == 0 || s[0] == 1 || s[0] == 2) {
		return s[8:]
	}
	return s
}
