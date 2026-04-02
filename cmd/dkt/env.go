package dkt

import (
	"context"
	"fmt"
	"runtime"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/brunokazadi/dkt/internal/config"
	"github.com/brunokazadi/dkt/internal/ui"
)

func envCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "env",
		Short: "Manage dkt configuration and Docker connection info",
	}

	cmd.AddCommand(envShowCmd())
	cmd.AddCommand(envDoctorCmd())

	return cmd
}

// --- show --------------------------------------------------------------------

func envShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Print current configuration (Docker host, config file, etc.)",
		RunE:  runEnvShow,
	}
}

func runEnvShow(cmd *cobra.Command, _ []string) error {
	config.InitOutput()

	info := map[string]string{
		"config_file": viper.ConfigFileUsed(),
		"docker_host": viper.GetString("docker_host"),
		"output":      viper.GetString("output"),
		"verbose":     fmt.Sprintf("%v", viper.GetBool("verbose")),
		"go_version":  runtime.Version(),
		"os_arch":     runtime.GOOS + "/" + runtime.GOARCH,
		"dkt_version": rootCmd.Version,
	}

	if ui.IsJSON() {
		return ui.JSON(info)
	}

	ui.Bold("dkt configuration")
	ui.Blank()

	cfgFile := info["config_file"]
	if cfgFile == "" {
		cfgFile = "(none — using defaults)"
	}
	ui.KV("Config file", cfgFile)

	dockerHost := info["docker_host"]
	if dockerHost == "" {
		dockerHost = "(default: $DOCKER_HOST or unix socket)"
	}
	ui.KV("Docker host", dockerHost)

	ui.KV("Output format", info["output"])
	ui.KV("Verbose", info["verbose"])
	ui.KV("dkt version", info["dkt_version"])
	ui.KV("Go version", info["go_version"])
	ui.KV("OS/Arch", info["os_arch"])

	return nil
}

// --- doctor ------------------------------------------------------------------

func envDoctorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check that Docker is reachable and the environment is healthy",
		RunE:  runEnvDoctor,
	}
}

func runEnvDoctor(_ *cobra.Command, _ []string) error {
	config.InitOutput()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	type checkResult struct {
		Name   string `json:"name"`
		Status string `json:"status"` // pass | warn | fail
		Detail string `json:"detail,omitempty"`
	}
	var checks []checkResult
	allPassed := true

	ui.Bold("dkt doctor")
	ui.Blank()

	// 1. Docker connectivity
	client, err := config.DockerClient()
	if err != nil {
		ui.Fail("Docker client: %v", err)
		checks = append(checks, checkResult{Name: "docker_client", Status: "fail", Detail: err.Error()})
		if ui.IsJSON() {
			return ui.JSON(checks)
		}
		return err
	}
	defer client.Close()

	if err := client.Ping(ctx); err != nil {
		ui.Fail("Docker daemon: unreachable — %v", err)
		checks = append(checks, checkResult{Name: "docker_ping", Status: "fail", Detail: err.Error()})
		allPassed = false
	} else {
		ui.Success("Docker daemon: reachable")
		checks = append(checks, checkResult{Name: "docker_ping", Status: "pass"})
	}

	// 2. Server version
	ver, err := client.ServerVersion(ctx)
	if err != nil {
		ui.Warn("Server version: could not determine — %v", err)
		checks = append(checks, checkResult{Name: "server_version", Status: "warn", Detail: err.Error()})
	} else {
		ui.Success("Server version: %s", ver)
		checks = append(checks, checkResult{Name: "server_version", Status: "pass", Detail: ver})
	}

	// 3. System info
	info, err := client.Info(ctx)
	if err != nil || info == nil {
		detail := "unknown error"
		if err != nil {
			detail = err.Error()
		}
		ui.Warn("System info: could not retrieve — %v", detail)
		checks = append(checks, checkResult{Name: "system_info", Status: "warn", Detail: detail})

		// Cannot continue safely without system info — skip remaining checks.
		if ui.IsJSON() {
			return ui.JSON(checks)
		}
		ui.Blank()
		if allPassed {
			ui.Warn("Some checks could not complete.")
		} else {
			ui.Fail("Docker is not reachable. Check that Docker is running and DOCKER_HOST is set correctly.")
			ui.Plain("  Tip: run 'docker context inspect | grep Host' to find your Docker socket")
			ui.Plain("  Then: export DOCKER_HOST=unix:///path/to/docker.sock")
		}
		return nil
	}

	// If we get here, info is guaranteed non-nil.
	ui.Success("OS: %s (%s)", info.OS, info.Arch)
	ui.Success("Storage driver: %s", info.Driver)
	ui.Success("Containers: %d running, %d stopped, %d total",
		info.ContainersRunning, info.ContainersStopped, info.Containers)
	ui.Success("Images: %d", info.Images)

	memGB := float64(info.MemTotal) / (1024 * 1024 * 1024)
	ui.Success("Resources: %d CPUs, %.1f GB memory", info.CPUs, memGB)

	checks = append(checks, checkResult{
		Name:   "system_info",
		Status: "pass",
		Detail: fmt.Sprintf("os=%s arch=%s driver=%s cpus=%d mem=%.1fGB containers=%d images=%d",
			info.OS, info.Arch, info.Driver, info.CPUs, memGB, info.Containers, info.Images),
	})

	// 4. Resource warnings
	if !info.MemoryLimit {
		ui.Warn("Memory limit support: disabled (containers cannot be memory-constrained)")
		checks = append(checks, checkResult{Name: "memory_limit", Status: "warn", Detail: "disabled"})
	} else {
		checks = append(checks, checkResult{Name: "memory_limit", Status: "pass"})
	}

	if !info.SwapLimit {
		ui.Warn("Swap limit support: disabled")
		checks = append(checks, checkResult{Name: "swap_limit", Status: "warn", Detail: "disabled"})
	} else {
		checks = append(checks, checkResult{Name: "swap_limit", Status: "pass"})
	}

	if memGB < 2 {
		ui.Warn("Low memory: %.1f GB — some containers may fail", memGB)
		allPassed = false
	}

	// 5. API version
	ui.Success("API version: %s", info.APIVersion)
	checks = append(checks, checkResult{Name: "api_version", Status: "pass", Detail: info.APIVersion})

	if ui.IsJSON() {
		return ui.JSON(checks)
	}

	ui.Blank()
	if allPassed {
		ui.Success("All checks passed — dkt is ready to use.")
	} else {
		ui.Warn("Some checks had warnings — dkt should still work, but review above.")
	}

	return nil
}
