package provision

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/brunokazadi/dkt/internal/docker"
	"github.com/brunokazadi/dkt/internal/ui"
)

// Engine orchestrates provisioning: pulling images, creating networks/volumes,
// starting containers in dependency order, and tearing everything down.
type Engine struct {
	docker docker.Client
	spec   *Spec
	prefix string
}

// NewEngine creates a provisioning engine for the given spec.
func NewEngine(client docker.Client, spec *Spec) *Engine {
	return &Engine{
		docker: client,
		spec:   spec,
		prefix: spec.Name + "_",
	}
}

// Up brings the full environment up in dependency order.
func (e *Engine) Up(ctx context.Context, detach bool) error {
	// 1. Validate.
	if errs := Validate(e.spec); len(errs) > 0 {
		for _, err := range errs {
			ui.Fail(err)
		}
		return fmt.Errorf("%d validation errors", len(errs))
	}

	// 2. Resolve dependency order.
	order, err := ResolveOrder(e.spec)
	if err != nil {
		return err
	}
	ui.Info("Start order: %s", strings.Join(order, " -> "))

	// 3. Create networks.
	if len(e.spec.Networks) > 0 {
		ui.Section("Creating networks")
		for name, net := range e.spec.Networks {
			fullName := e.prefix + name
			driver := net.Driver
			if driver == "" {
				driver = "bridge"
			}
			_, err := e.docker.CreateNetwork(ctx, fullName, driver)
			if err != nil {
				// Network may already exist — not fatal.
				ui.Warn("  network %s: %v (may already exist)", fullName, err)
			} else {
				ui.Success("  created network %s (%s)", fullName, driver)
			}
		}
	}

	// 4. Create volumes.
	if len(e.spec.Volumes) > 0 {
		ui.Section("Creating volumes")
		for name, vol := range e.spec.Volumes {
			fullName := e.prefix + name
			driver := vol.Driver
			if driver == "" {
				driver = "local"
			}
			if err := e.docker.CreateVolume(ctx, fullName, driver); err != nil {
				ui.Warn("  volume %s: %v (may already exist)", fullName, err)
			} else {
				ui.Success("  created volume %s (%s)", fullName, driver)
			}
		}
	}

	// 5. Pull images.
	ui.Section("Pulling images")
	for _, name := range order {
		svc := e.spec.Services[name]
		ui.Plain("  pulling %s for %s...", svc.Image, name)
		if err := e.docker.PullImage(ctx, svc.Image); err != nil {
			ui.Warn("  pull failed for %s: %v (using local image)", svc.Image, err)
		} else {
			ui.Success("  pulled %s", svc.Image)
		}
	}

	// 6. Create and start containers in order.
	ui.Section("Starting services")
	var startedIDs []string

	for _, name := range order {
		svc := e.spec.Services[name]
		containerName := e.prefix + name

		// Build creation options.
		opts := e.buildContainerOpts(name, svc, containerName)

		ui.Plain("  creating %s (%s)...", name, svc.Image)

		// Remove old container if it exists.
		_ = e.docker.RemoveContainer(ctx, containerName, true)

		// Create.
		id, err := e.docker.CreateContainer(ctx, opts)
		if err != nil {
			ui.Fail("  failed to create %s: %v", name, err)
			e.rollback(ctx, startedIDs)
			return fmt.Errorf("create %s: %w", name, err)
		}

		// Connect to networks.
		for _, netName := range svc.Networks {
			fullNet := e.prefix + netName
			if err := e.docker.ConnectNetwork(ctx, fullNet, id); err != nil {
				ui.Warn("  connect %s to %s: %v", name, fullNet, err)
			}
		}

		// Start.
		if err := e.docker.StartContainer(ctx, id); err != nil {
			ui.Fail("  failed to start %s: %v", name, err)
			e.rollback(ctx, startedIDs)
			return fmt.Errorf("start %s: %w", name, err)
		}

		startedIDs = append(startedIDs, id)

		// Wait for health check if defined.
		if svc.HealthCheck != nil {
			ui.Plain("  waiting for %s to become healthy...", name)
			if err := e.waitHealthy(ctx, id, svc); err != nil {
				ui.Fail("  %s failed health check: %v", name, err)
				e.rollback(ctx, startedIDs)
				return fmt.Errorf("health check %s: %w", name, err)
			}
			ui.Success("  %s is healthy", name)
		} else {
			ui.Success("  %s started (id: %s)", name, id[:12])
		}
	}

	ui.Blank()
	ui.Success("Environment %q is up (%d services)", e.spec.Name, len(order))
	return nil
}

// Down tears the environment down in reverse dependency order.
func (e *Engine) Down(ctx context.Context, removeVolumes bool) error {
	order, err := ReverseOrder(e.spec)
	if err != nil {
		// If order can't be resolved, just stop all known services.
		order = make([]string, 0, len(e.spec.Services))
		for name := range e.spec.Services {
			order = append(order, name)
		}
	}

	ui.Info("Stop order: %s", strings.Join(order, " -> "))

	// Stop and remove containers.
	ui.Section("Stopping services")
	for _, name := range order {
		containerName := e.prefix + name
		ui.Plain("  stopping %s...", name)

		if err := e.docker.StopContainer(ctx, containerName, 10); err != nil {
			ui.Warn("  stop %s: %v", name, err)
		}
		if err := e.docker.RemoveContainer(ctx, containerName, true); err != nil {
			ui.Warn("  remove %s: %v", name, err)
		} else {
			ui.Success("  removed %s", name)
		}
	}

	// Remove networks.
	if len(e.spec.Networks) > 0 {
		ui.Section("Removing networks")
		for name := range e.spec.Networks {
			fullName := e.prefix + name
			if err := e.docker.RemoveNetwork(ctx, fullName); err != nil {
				ui.Warn("  remove network %s: %v", fullName, err)
			} else {
				ui.Success("  removed network %s", fullName)
			}
		}
	}

	// Remove volumes if requested.
	if removeVolumes && len(e.spec.Volumes) > 0 {
		ui.Section("Removing volumes")
		for name := range e.spec.Volumes {
			fullName := e.prefix + name
			if err := e.docker.RemoveVolume(ctx, fullName, true); err != nil {
				ui.Warn("  remove volume %s: %v", fullName, err)
			} else {
				ui.Success("  removed volume %s", fullName)
			}
		}
	}

	ui.Blank()
	ui.Success("Environment %q is down", e.spec.Name)
	return nil
}

// Status reports the current state of all services in the spec.
func (e *Engine) Status(ctx context.Context) error {
	// List all containers that belong to this environment.
	containers, err := e.docker.ListContainers(ctx, docker.ListOptions{
		All: true,
		LabelFilters: map[string]string{
			"dkt.environment": e.spec.Name,
		},
	})
	if err != nil {
		return err
	}

	if ui.IsJSON() {
		return ui.JSON(containers)
	}

	if len(containers) == 0 {
		ui.Info("No running containers found for environment %q", e.spec.Name)

		// Show expected services.
		ui.Plain("Expected services:")
		for name, svc := range e.spec.Services {
			ui.Plain("  %s (%s) — not running", name, svc.Image)
		}
		return nil
	}

	headers := []string{"Service", "ID", "Image", "State", "Status", "Ports"}
	rows := make([][]string, 0, len(containers))
	for _, c := range containers {
		svcName := c.Labels["dkt.service"]
		if svcName == "" {
			svcName = c.Name
		}
		rows = append(rows, []string{svcName, c.ID, c.Image, c.State, c.Status, fmtPorts(c.Ports)})
	}
	ui.Table(headers, rows)
	return nil
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

func (e *Engine) buildContainerOpts(name string, svc Service, containerName string) docker.CreateContainerOptions {
	// Build env vars.
	env := make([]string, 0, len(svc.Env))
	for k, v := range svc.Env {
		env = append(env, k+"="+v)
	}

	// Build port mappings.
	ports := make([]docker.PortMapping, 0, len(svc.Ports))
	for _, p := range svc.Ports {
		parts := strings.SplitN(p, ":", 2)
		if len(parts) == 2 {
			ports = append(ports, docker.PortMapping{
				HostPort:      parts[0],
				ContainerPort: parts[1],
				Proto:         "tcp",
			})
		}
	}

	// Build volume mounts.
	volumes := make([]docker.VolumeMount, 0, len(svc.Volumes))
	for _, v := range svc.Volumes {
		parts := strings.SplitN(v, ":", 3)
		vm := docker.VolumeMount{}
		if len(parts) >= 2 {
			src := parts[0]
			// Prefix named volumes.
			if src != "" && src[0] != '/' && src[0] != '.' {
				src = e.prefix + src
			}
			vm.Source = src
			vm.Target = parts[1]
		}
		if len(parts) == 3 && parts[2] == "ro" {
			vm.ReadOnly = true
		}
		volumes = append(volumes, vm)
	}

	// Build labels.
	labels := map[string]string{
		"managed-by":      "dkt",
		"dkt.environment": e.spec.Name,
		"dkt.service":     name,
	}
	for k, v := range svc.Labels {
		labels[k] = v
	}

	// Build health check.
	var hc *docker.HealthCheckConfig
	if svc.HealthCheck != nil {
		hc = &docker.HealthCheckConfig{
			Test:     svc.HealthCheck.Test,
			Interval: svc.HealthCheck.Interval,
			Timeout:  svc.HealthCheck.Timeout,
			Retries:  svc.HealthCheck.Retries,
		}
	}

	return docker.CreateContainerOptions{
		Name:        containerName,
		Image:       svc.Image,
		Env:         env,
		Ports:       ports,
		Volumes:     volumes,
		Command:     svc.Command,
		Labels:      labels,
		HealthCheck: hc,
	}
}

func (e *Engine) waitHealthy(ctx context.Context, containerID string, svc Service) error {
	interval := 5 * time.Second
	if svc.HealthCheck.Interval != "" {
		if d, err := time.ParseDuration(svc.HealthCheck.Interval); err == nil {
			interval = d
		}
	}

	retries := svc.HealthCheck.Retries
	if retries <= 0 {
		retries = 10
	}

	for i := 0; i < retries; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}

		detail, err := e.docker.InspectContainer(ctx, containerID)
		if err != nil {
			continue
		}
		if detail.Health != nil && detail.Health.Status == "healthy" {
			return nil
		}
		if detail.Health != nil && detail.Health.Status == "unhealthy" {
			return fmt.Errorf("container reported unhealthy: %s", detail.Health.Log)
		}
	}

	return fmt.Errorf("timed out after %d retries (interval: %s)", retries, interval)
}

func (e *Engine) rollback(ctx context.Context, containerIDs []string) {
	ui.Warn("Rolling back %d started containers...", len(containerIDs))
	for i := len(containerIDs) - 1; i >= 0; i-- {
		_ = e.docker.StopContainer(ctx, containerIDs[i], 5)
		_ = e.docker.RemoveContainer(ctx, containerIDs[i], true)
	}
}

func fmtPorts(ports []docker.PortBinding) string {
	if len(ports) == 0 {
		return ""
	}
	parts := make([]string, 0, len(ports))
	for _, p := range ports {
		if p.HostPort != "" && p.HostPort != "0" {
			parts = append(parts, fmt.Sprintf("%s:%s->%d/%s", p.HostIP, p.HostPort, p.Target, p.Proto))
		}
	}
	return strings.Join(parts, ", ")
}
