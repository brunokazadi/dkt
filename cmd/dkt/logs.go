package dkt

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	"github.com/spf13/cobra"

	"github.com/brunokazadi/dkt/internal/config"
	"github.com/brunokazadi/dkt/internal/docker"
	"github.com/brunokazadi/dkt/internal/logs"
	"github.com/brunokazadi/dkt/internal/ui"
)

func logsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "logs",
		Short: "Parse, filter, and tail container logs",
		Long: `Stream or search container logs with structured filtering.
Supports grep-style matching, JSON log parsing, severity filtering,
and time-range queries.`,
	}

	cmd.AddCommand(logsTailCmd())
	cmd.AddCommand(logsSearchCmd())
	cmd.AddCommand(logsExportCmd())

	return cmd
}

// --- tail --------------------------------------------------------------------

func logsTailCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:               "tail [CONTAINER]",
		Short:             "Live-stream container logs with optional filtering",
		Args:              cobra.ExactArgs(1),
		RunE:              runLogsTail,
		ValidArgsFunction: containerNameCompletion,
	}

	cmd.Flags().String("since", "5m", "show logs since duration (e.g. 5m, 1h)")
	cmd.Flags().String("tail", "100", "number of lines to show from end (or 'all')")
	cmd.Flags().BoolP("follow", "f", false, "follow log output (live stream)")
	cmd.Flags().Bool("timestamps", false, "show timestamps")
	cmd.Flags().String("grep", "", "filter lines matching this pattern")
	cmd.Flags().String("level", "", "minimum log level: debug|info|warn|error|fatal")
	cmd.Flags().String("format", "text", "output format: text | json")

	return cmd
}

func runLogsTail(cmd *cobra.Command, args []string) error {
	config.InitOutput()

	client, err := config.DockerClient()
	if err != nil {
		return err
	}
	defer client.Close()

	follow, _ := cmd.Flags().GetBool("follow")
	since, _ := cmd.Flags().GetString("since")
	tail, _ := cmd.Flags().GetString("tail")
	timestamps, _ := cmd.Flags().GetBool("timestamps")
	grep, _ := cmd.Flags().GetString("grep")
	level, _ := cmd.Flags().GetString("level")
	format, _ := cmd.Flags().GetString("format")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	reader, err := client.ContainerLogs(ctx, args[0], docker.LogOptions{
		Follow:     follow,
		Since:      since,
		Tail:       tail,
		Timestamps: timestamps,
	})
	if err != nil {
		return err
	}
	defer reader.Close()

	// Build filter.
	filter := logs.Filter{
		Grep: grep,
	}
	if level != "" {
		filter.MinLevel = logs.Level(levelNormalize(level))
	}

	matcher, err := logs.NewMatcher(filter)
	if err != nil {
		return fmt.Errorf("invalid filter: %w", err)
	}

	parser := logs.NewParser()
	formatter := logs.NewFormatter(format)
	scanner := bufio.NewScanner(reader)

	for scanner.Scan() {
		line := scanner.Text()
		entry := parser.Parse(line, "stdout")

		if !matcher.Match(entry) {
			continue
		}

		if err := formatter.Write(os.Stdout, entry); err != nil {
			return err
		}
	}

	if err := scanner.Err(); err != nil && err != io.EOF {
		if ctx.Err() != nil {
			return nil // Ctrl+C
		}
		return fmt.Errorf("reading logs: %w", err)
	}
	return nil
}

// --- search ------------------------------------------------------------------

func logsSearchCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:               "search [CONTAINER] [PATTERN]",
		Short:             "Search historical logs for a pattern",
		Args:              cobra.ExactArgs(2),
		RunE:              runLogsSearch,
		ValidArgsFunction: containerNameCompletion,
	}

	cmd.Flags().BoolP("case-sensitive", "s", false, "case-sensitive matching")
	cmd.Flags().IntP("context", "C", 0, "show N lines of context around matches")
	cmd.Flags().String("level", "", "minimum log level filter")
	cmd.Flags().String("tail", "5000", "number of historical lines to search")

	return cmd
}

func runLogsSearch(cmd *cobra.Command, args []string) error {
	config.InitOutput()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	client, err := config.DockerClient()
	if err != nil {
		return err
	}
	defer client.Close()

	caseSensitive, _ := cmd.Flags().GetBool("case-sensitive")
	contextLines, _ := cmd.Flags().GetInt("context")
	level, _ := cmd.Flags().GetString("level")
	tail, _ := cmd.Flags().GetString("tail")

	reader, err := client.ContainerLogs(ctx, args[0], docker.LogOptions{
		Tail: tail,
	})
	if err != nil {
		return err
	}
	defer reader.Close()

	// Parse all lines first.
	parser := logs.NewParser()
	scanner := bufio.NewScanner(reader)
	var entries []logs.Entry

	for scanner.Scan() {
		entries = append(entries, parser.Parse(scanner.Text(), "stdout"))
	}

	ui.Info("Parsed %d lines (format: %s)", len(entries), parser.String())

	// Build filter.
	filter := logs.Filter{
		Grep:          args[1],
		CaseSensitive: caseSensitive,
	}
	if level != "" {
		filter.MinLevel = logs.Level(levelNormalize(level))
	}

	// Search with context.
	var results []logs.Entry
	if contextLines > 0 {
		results, err = logs.SearchWithContext(entries, filter, contextLines)
	} else {
		results, err = logs.FilterEntries(entries, filter)
	}
	if err != nil {
		return err
	}

	if ui.IsJSON() {
		return ui.JSON(results)
	}

	if len(results) == 0 {
		ui.Info("No matches found for %q", args[1])
		return nil
	}

	formatter := logs.NewFormatter("text")
	for _, e := range results {
		_ = formatter.Write(os.Stdout, e)
	}
	ui.Blank()
	ui.Info("Found %d matching lines", len(results))

	return nil
}

// --- export ------------------------------------------------------------------

func logsExportCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:               "export [CONTAINER]",
		Short:             "Export logs to a file (plain text, JSON, or CSV)",
		Args:              cobra.ExactArgs(1),
		RunE:              runLogsExport,
		ValidArgsFunction: containerNameCompletion,
	}

	cmd.Flags().StringP("file", "f", "", "output file path (default: stdout)")
	cmd.Flags().String("format", "text", "output format: text | json | csv")
	cmd.Flags().String("since", "", "show logs since (e.g. 5m, 1h, 2024-01-01)")
	cmd.Flags().String("tail", "all", "number of lines from end")
	cmd.Flags().String("level", "", "minimum log level filter")
	cmd.Flags().String("grep", "", "filter lines matching this pattern")

	return cmd
}

func runLogsExport(cmd *cobra.Command, args []string) error {
	config.InitOutput()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	client, err := config.DockerClient()
	if err != nil {
		return err
	}
	defer client.Close()

	outFile, _ := cmd.Flags().GetString("file")
	format, _ := cmd.Flags().GetString("format")
	since, _ := cmd.Flags().GetString("since")
	tail, _ := cmd.Flags().GetString("tail")
	level, _ := cmd.Flags().GetString("level")
	grep, _ := cmd.Flags().GetString("grep")

	reader, err := client.ContainerLogs(ctx, args[0], docker.LogOptions{
		Since: since,
		Tail:  tail,
	})
	if err != nil {
		return err
	}
	defer reader.Close()

	// Determine output writer.
	var w io.Writer = os.Stdout
	if outFile != "" {
		f, err := os.Create(outFile)
		if err != nil {
			return fmt.Errorf("create output file: %w", err)
		}
		defer f.Close()
		w = f
	}

	// Build optional filter.
	hasFilter := level != "" || grep != ""
	var matcher *logs.Matcher
	if hasFilter {
		filter := logs.Filter{Grep: grep}
		if level != "" {
			filter.MinLevel = logs.Level(levelNormalize(level))
		}
		matcher, err = logs.NewMatcher(filter)
		if err != nil {
			return fmt.Errorf("invalid filter: %w", err)
		}
	}

	parser := logs.NewParser()
	formatter := logs.NewFormatter(format)
	scanner := bufio.NewScanner(reader)
	count := 0

	for scanner.Scan() {
		entry := parser.Parse(scanner.Text(), "stdout")

		if matcher != nil && !matcher.Match(entry) {
			continue
		}

		if err := formatter.Write(w, entry); err != nil {
			return err
		}
		count++
	}

	if err := formatter.Flush(w); err != nil {
		return err
	}

	if outFile != "" {
		ui.Success("Exported %d entries to %s (format: %s)", count, outFile, format)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func levelNormalize(s string) string {
	switch s {
	case "debug", "DEBUG":
		return "DEBUG"
	case "info", "INFO":
		return "INFO"
	case "warn", "WARN", "warning", "WARNING":
		return "WARN"
	case "error", "ERROR", "err", "ERR":
		return "ERROR"
	case "fatal", "FATAL", "critical", "CRITICAL":
		return "FATAL"
	default:
		return "UNKNOWN"
	}
}
