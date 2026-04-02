// Package logs provides structured log parsing, filtering, and export
// for Docker container logs.
package logs

import "time"

// Entry represents a single parsed log line.
type Entry struct {
	Timestamp time.Time `json:"timestamp"`
	Stream    string    `json:"stream"`    // stdout | stderr
	Level     Level     `json:"level"`     // parsed log level
	Message   string    `json:"message"`   // the log line content
	Fields    map[string]string `json:"fields,omitempty"` // extracted structured fields
	Raw       string    `json:"-"`         // original unparsed line
}

// Level enumerates recognized log severities.
type Level string

const (
	LevelDebug   Level = "DEBUG"
	LevelInfo    Level = "INFO"
	LevelWarn    Level = "WARN"
	LevelError   Level = "ERROR"
	LevelFatal   Level = "FATAL"
	LevelUnknown Level = "UNKNOWN"
)

// Filter defines criteria for selecting log entries.
type Filter struct {
	MinLevel    Level  // only entries at this level or above
	Grep        string // substring or regex match
	Since       time.Time
	Until       time.Time
	CaseSensitive bool
}
