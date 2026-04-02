package dkt

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/brunokazadi/dkt/internal/config"
	"github.com/brunokazadi/dkt/internal/docker"
	"github.com/brunokazadi/dkt/internal/ui"
)

func containerCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "container",
		Aliases: []string{"c", "ct"},
		Short:   "Manage Docker containers",
		Long:    "List, inspect, start, stop, and remove containers with sensible defaults.",
	}

	cmd.AddCommand(containerListCmd())
	cmd.AddCommand(containerStopCmd())
	cmd.AddCommand(containerRemoveCmd())
	cmd.AddCommand(containerInspectCmd())

	return cmd
}

// --- list -------------------------------------------------------------------

func containerListCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List running containers (or all with -a)",
		RunE:    runContainerList,
	}

	cmd.Flags().BoolP("all", "a", false, "show all containers, not just running")
	cmd.Flags().BoolP("quiet", "q", false, "only display container IDs")
	cmd.Flags().StringP("label", "l", "", "filter by label (e.g. app=web)")

	return cmd
}

func runContainerList(cmd *cobra.Command, _ []string) error {
	config.InitOutput()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	client, err := config.DockerClient()
	if err != nil {
		return err
	}
	defer client.Close()

	all, _ := cmd.Flags().GetBool("all")
	quiet, _ := cmd.Flags().GetBool("quiet")
	labelStr, _ := cmd.Flags().GetString("label")

	labels := parseLabel(labelStr)

	containers, err := client.ListContainers(ctx, docker.ListOptions{
		All:          all,
		LabelFilters: labels,
	})
	if err != nil {
		return err
	}

	if ui.IsJSON() {
		return ui.JSON(containers)
	}

	if quiet {
		for _, c := range containers {
			ui.Plain(c.ID)
		}
		return nil
	}

	if len(containers) == 0 {
		ui.Info("No containers found. Use -a to include stopped containers.")
		return nil
	}

	headers := []string{"ID", "Name", "Image", "State", "Status", "Ports"}
	rows := make([][]string, 0, len(containers))
	for _, c := range containers {
		rows = append(rows, []string{
			c.ID,
			c.Name,
			truncate(c.Image, 30),
			c.State,
			c.Status,
			formatPorts(c.Ports),
		})
	}
	ui.Table(headers, rows)
	return nil
}

// --- stop --------------------------------------------------------------------

func containerStopCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:               "stop [CONTAINER...]",
		Short:             "Gracefully stop one or more containers",
		Args:              cobra.MinimumNArgs(1),
		RunE:              runContainerStop,
		ValidArgsFunction: containerNameCompletion,
	}

	cmd.Flags().IntP("timeout", "t", 10, "seconds to wait before killing")
	return cmd
}

func runContainerStop(cmd *cobra.Command, args []string) error {
	config.InitOutput()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	client, err := config.DockerClient()
	if err != nil {
		return err
	}
	defer client.Close()

	timeout, _ := cmd.Flags().GetInt("timeout")

	type result struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Error  string `json:"error,omitempty"`
	}
	var results []result
	var failed bool

	for _, id := range args {
		if err := client.StopContainer(ctx, id, timeout); err != nil {
			ui.Fail("failed to stop %s: %v", id, err)
			results = append(results, result{ID: id, Status: "error", Error: err.Error()})
			failed = true
		} else {
			ui.Success("stopped %s", id)
			results = append(results, result{ID: id, Status: "stopped"})
		}
	}

	if ui.IsJSON() {
		return ui.JSON(results)
	}
	if failed {
		return fmt.Errorf("one or more containers failed to stop")
	}
	return nil
}

// --- remove ------------------------------------------------------------------

func containerRemoveCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:               "remove [CONTAINER...]",
		Aliases:           []string{"rm"},
		Short:             "Remove stopped containers",
		Args:              cobra.MinimumNArgs(1),
		RunE:              runContainerRemove,
		ValidArgsFunction: containerNameCompletion,
	}

	cmd.Flags().BoolP("force", "f", false, "force remove running containers")
	return cmd
}

func runContainerRemove(cmd *cobra.Command, args []string) error {
	config.InitOutput()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client, err := config.DockerClient()
	if err != nil {
		return err
	}
	defer client.Close()

	force, _ := cmd.Flags().GetBool("force")

	type result struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Error  string `json:"error,omitempty"`
	}
	var results []result
	var failed bool

	for _, id := range args {
		if err := client.RemoveContainer(ctx, id, force); err != nil {
			ui.Fail("failed to remove %s: %v", id, err)
			results = append(results, result{ID: id, Status: "error", Error: err.Error()})
			failed = true
		} else {
			ui.Success("removed %s", id)
			results = append(results, result{ID: id, Status: "removed"})
		}
	}

	if ui.IsJSON() {
		return ui.JSON(results)
	}
	if failed {
		return fmt.Errorf("one or more containers failed to remove")
	}
	return nil
}

// --- inspect -----------------------------------------------------------------

func containerInspectCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "inspect [CONTAINER]",
		Short:             "Show detailed container info (ports, mounts, env, health)",
		Args:              cobra.ExactArgs(1),
		RunE:              runContainerInspect,
		ValidArgsFunction: containerNameCompletion,
	}
}

func runContainerInspect(_ *cobra.Command, args []string) error {
	config.InitOutput()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	client, err := config.DockerClient()
	if err != nil {
		return err
	}
	defer client.Close()

	detail, err := client.InspectContainer(ctx, args[0])
	if err != nil {
		return err
	}

	if ui.IsJSON() {
		return ui.JSON(detail)
	}

	ui.Bold("%s (%s)", detail.Name, detail.ID)
	ui.Blank()
	ui.KV("Image", detail.Image)
	ui.KV("State", detail.State)

	if len(detail.Ports) > 0 {
		ui.Section("Ports")
		for _, p := range detail.Ports {
			if p.HostPort != "" && p.HostPort != "0" {
				ui.Plain("  %s:%s -> %d/%s", p.HostIP, p.HostPort, p.Target, p.Proto)
			} else {
				ui.Plain("  %d/%s", p.Target, p.Proto)
			}
		}
	}

	if len(detail.Env) > 0 {
		ui.Section("Environment")
		for _, e := range detail.Env {
			ui.Plain("  %s", e)
		}
	}

	if len(detail.Mounts) > 0 {
		ui.Section("Mounts")
		for _, m := range detail.Mounts {
			ro := ""
			if m.ReadOnly {
				ro = " (ro)"
			}
			ui.Plain("  [%s] %s -> %s%s", m.Type, m.Source, m.Destination, ro)
		}
	}

	if len(detail.NetworkIDs) > 0 {
		ui.Section("Networks")
		for name, ip := range detail.NetworkIDs {
			ui.Plain("  %s: %s", name, ip)
		}
	}

	if detail.Health != nil {
		ui.Section("Health")
		ui.KV("Status", detail.Health.Status)
		if detail.Health.FailingStreak > 0 {
			ui.KV("Failing streak", fmt.Sprintf("%d", detail.Health.FailingStreak))
		}
		if detail.Health.Log != "" {
			ui.KV("Last check", truncate(detail.Health.Log, 80))
		}
	}

	return nil
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func formatPorts(ports []docker.PortBinding) string {
	if len(ports) == 0 {
		return ""
	}
	parts := make([]string, 0, len(ports))
	for _, p := range ports {
		if p.HostPort != "" && p.HostPort != "0" {
			parts = append(parts, fmt.Sprintf("%s:%s->%d/%s", p.HostIP, p.HostPort, p.Target, p.Proto))
		} else {
			parts = append(parts, fmt.Sprintf("%d/%s", p.Target, p.Proto))
		}
	}
	return strings.Join(parts, ", ")
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}

func parseLabel(s string) map[string]string {
	labels := make(map[string]string)
	if s == "" {
		return labels
	}
	parts := strings.SplitN(s, "=", 2)
	if len(parts) == 2 {
		labels[parts[0]] = parts[1]
	} else {
		labels[parts[0]] = ""
	}
	return labels
}
