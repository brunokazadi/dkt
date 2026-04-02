package docker

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/api/types/volume"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
)

// Ensure sdkClient satisfies the Client interface at compile time.
var _ Client = (*sdkClient)(nil)

// sdkClient wraps the official Docker SDK client.
type sdkClient struct {
	api *client.Client
}

// New creates a Client that talks to the Docker daemon.
// Pass an empty host to use the default socket / DOCKER_HOST env.
func New(host string) (Client, error) {
	opts := []client.Opt{
		client.FromEnv,
		client.WithAPIVersionNegotiation(),
	}
	if host != "" {
		opts = append(opts, client.WithHost(host))
	}

	c, err := client.NewClientWithOpts(opts...)
	if err != nil {
		return nil, fmt.Errorf("docker client init: %w", err)
	}

	return &sdkClient{api: c}, nil
}

// ---------------------------------------------------------------------------
// Lifecycle
// ---------------------------------------------------------------------------

func (s *sdkClient) Ping(ctx context.Context) error {
	_, err := s.api.Ping(ctx)
	if err != nil {
		return fmt.Errorf("docker ping: %w", err)
	}
	return nil
}

func (s *sdkClient) ServerVersion(ctx context.Context) (string, error) {
	v, err := s.api.ServerVersion(ctx)
	if err != nil {
		return "", fmt.Errorf("docker version: %w", err)
	}
	return v.Version, nil
}

// ---------------------------------------------------------------------------
// Containers
// ---------------------------------------------------------------------------

func (s *sdkClient) ListContainers(ctx context.Context, opts ListOptions) ([]ContainerSummary, error) {
	f := filters.NewArgs()
	for k, v := range opts.LabelFilters {
		f.Add("label", k+"="+v)
	}

	raw, err := s.api.ContainerList(ctx, container.ListOptions{
		All:     opts.All,
		Filters: f,
	})
	if err != nil {
		return nil, fmt.Errorf("container list: %w", err)
	}

	out := make([]ContainerSummary, 0, len(raw))
	for _, c := range raw {
		name := ""
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}

		ports := make([]PortBinding, 0, len(c.Ports))
		for _, p := range c.Ports {
			ports = append(ports, PortBinding{
				HostIP:   p.IP,
				HostPort: fmt.Sprintf("%d", p.PublicPort),
				Proto:    p.Type,
				Target:   p.PrivatePort,
			})
		}

		out = append(out, ContainerSummary{
			ID:      c.ID[:12],
			Name:    name,
			Image:   c.Image,
			State:   c.State,
			Status:  c.Status,
			Ports:   ports,
			Labels:  c.Labels,
			Created: c.Created,
		})
	}
	return out, nil
}

func (s *sdkClient) InspectContainer(ctx context.Context, id string) (*ContainerDetail, error) {
	raw, err := s.api.ContainerInspect(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("container inspect %s: %w", id, err)
	}

	name := strings.TrimPrefix(raw.Name, "/")

	// Ports
	ports := make([]PortBinding, 0)
	for port, bindings := range raw.NetworkSettings.Ports {
		for _, b := range bindings {
			ports = append(ports, PortBinding{
				HostIP:   b.HostIP,
				HostPort: b.HostPort,
				Proto:    port.Proto(),
				Target:   uint16(port.Int()),
			})
		}
	}

	// Mounts
	mounts := make([]Mount, 0, len(raw.Mounts))
	for _, m := range raw.Mounts {
		mounts = append(mounts, Mount{
			Type:        string(m.Type),
			Source:      m.Source,
			Destination: m.Destination,
			ReadOnly:    !m.RW,
		})
	}

	// Networks
	nets := make(map[string]string)
	if raw.NetworkSettings != nil {
		for name, net := range raw.NetworkSettings.Networks {
			nets[name] = net.IPAddress
		}
	}

	// Health
	var health *HealthStatus
	if raw.State.Health != nil {
		h := raw.State.Health
		lastLog := ""
		if len(h.Log) > 0 {
			lastLog = h.Log[len(h.Log)-1].Output
		}
		health = &HealthStatus{
			Status:        string(h.Status),
			FailingStreak: h.FailingStreak,
			Log:           strings.TrimSpace(lastLog),
		}
	}

	// Parse created time.
	var createdUnix int64
	if t, err := time.Parse(time.RFC3339Nano, raw.Created); err == nil {
		createdUnix = t.Unix()
	}

	detail := &ContainerDetail{
		ContainerSummary: ContainerSummary{
			ID:      raw.ID[:12],
			Name:    name,
			Image:   raw.Config.Image,
			State:   raw.State.Status,
			Status:  raw.State.Status,
			Ports:   ports,
			Labels:  raw.Config.Labels,
			Created: createdUnix,
		},
		Env:        raw.Config.Env,
		Mounts:     mounts,
		NetworkIDs: nets,
		Health:     health,
	}

	return detail, nil
}

func (s *sdkClient) StopContainer(ctx context.Context, id string, timeoutSec int) error {
	timeout := timeoutSec
	err := s.api.ContainerStop(ctx, id, container.StopOptions{
		Timeout: &timeout,
	})
	if err != nil {
		return fmt.Errorf("container stop %s: %w", id, err)
	}
	return nil
}

func (s *sdkClient) RemoveContainer(ctx context.Context, id string, force bool) error {
	err := s.api.ContainerRemove(ctx, id, container.RemoveOptions{
		Force: force,
	})
	if err != nil {
		return fmt.Errorf("container remove %s: %w", id, err)
	}
	return nil
}

func (s *sdkClient) CreateContainer(ctx context.Context, opts CreateContainerOptions) (string, error) {
	// Build exposed ports and port bindings.
	exposedPorts := nat.PortSet{}
	portBindings := nat.PortMap{}

	for _, pm := range opts.Ports {
		proto := pm.Proto
		if proto == "" {
			proto = "tcp"
		}
		cPort, err := nat.NewPort(proto, pm.ContainerPort)
		if err != nil {
			return "", fmt.Errorf("invalid port %s: %w", pm.ContainerPort, err)
		}
		exposedPorts[cPort] = struct{}{}
		portBindings[cPort] = []nat.PortBinding{
			{HostIP: "0.0.0.0", HostPort: pm.HostPort},
		}
	}

	// Build mounts.
	var mounts []container.DeviceMapping
	var binds []string
	for _, vm := range opts.Volumes {
		bind := vm.Source + ":" + vm.Target
		if vm.ReadOnly {
			bind += ":ro"
		}
		binds = append(binds, bind)
	}

	// Build healthcheck.
	var hc *container.HealthConfig
	if opts.HealthCheck != nil {
		hc = &container.HealthConfig{
			Test: opts.HealthCheck.Test,
		}
		if opts.HealthCheck.Interval != "" {
			if d, err := time.ParseDuration(opts.HealthCheck.Interval); err == nil {
				hc.Interval = d
			}
		}
		if opts.HealthCheck.Timeout != "" {
			if d, err := time.ParseDuration(opts.HealthCheck.Timeout); err == nil {
				hc.Timeout = d
			}
		}
		if opts.HealthCheck.Retries > 0 {
			hc.Retries = opts.HealthCheck.Retries
		}
	}

	_ = mounts // DeviceMapping not used for volume mounts

	resp, err := s.api.ContainerCreate(ctx,
		&container.Config{
			Image:        opts.Image,
			Env:          opts.Env,
			Cmd:          opts.Command,
			Labels:       opts.Labels,
			ExposedPorts: exposedPorts,
			Healthcheck:  hc,
		},
		&container.HostConfig{
			PortBindings: portBindings,
			Binds:        binds,
		},
		nil, // networking config — we attach networks separately
		nil, // platform
		opts.Name,
	)
	if err != nil {
		return "", fmt.Errorf("container create %s: %w", opts.Name, err)
	}

	return resp.ID, nil
}

func (s *sdkClient) StartContainer(ctx context.Context, id string) error {
	if err := s.api.ContainerStart(ctx, id, container.StartOptions{}); err != nil {
		return fmt.Errorf("container start %s: %w", id, err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Logs
// ---------------------------------------------------------------------------

func (s *sdkClient) ContainerLogs(ctx context.Context, id string, opts LogOptions) (io.ReadCloser, error) {
	reader, err := s.api.ContainerLogs(ctx, id, container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Follow:     opts.Follow,
		Since:      opts.Since,
		Until:      opts.Until,
		Tail:       opts.Tail,
		Timestamps: opts.Timestamps,
	})
	if err != nil {
		return nil, fmt.Errorf("container logs %s: %w", id, err)
	}
	return reader, nil
}

// ---------------------------------------------------------------------------
// Images
// ---------------------------------------------------------------------------

func (s *sdkClient) PullImage(ctx context.Context, ref string) error {
	reader, err := s.api.ImagePull(ctx, ref, image.PullOptions{})
	if err != nil {
		return fmt.Errorf("image pull %s: %w", ref, err)
	}
	defer reader.Close()
	// Drain the pull progress to completion.
	_, _ = io.Copy(io.Discard, reader)
	return nil
}

// ---------------------------------------------------------------------------
// Networks
// ---------------------------------------------------------------------------

func (s *sdkClient) CreateNetwork(ctx context.Context, name string, driver string) (string, error) {
	if driver == "" {
		driver = "bridge"
	}
	resp, err := s.api.NetworkCreate(ctx, name, network.CreateOptions{
		Driver: driver,
		Labels: map[string]string{"managed-by": "dkt"},
	})
	if err != nil {
		return "", fmt.Errorf("network create %s: %w", name, err)
	}
	return resp.ID, nil
}

func (s *sdkClient) RemoveNetwork(ctx context.Context, name string) error {
	if err := s.api.NetworkRemove(ctx, name); err != nil {
		return fmt.Errorf("network remove %s: %w", name, err)
	}
	return nil
}

func (s *sdkClient) ConnectNetwork(ctx context.Context, networkName string, containerID string) error {
	if err := s.api.NetworkConnect(ctx, networkName, containerID, nil); err != nil {
		return fmt.Errorf("network connect %s to %s: %w", containerID, networkName, err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Volumes
// ---------------------------------------------------------------------------

func (s *sdkClient) CreateVolume(ctx context.Context, name string, driver string) error {
	if driver == "" {
		driver = "local"
	}
	_, err := s.api.VolumeCreate(ctx, volume.CreateOptions{
		Name:   name,
		Driver: driver,
		Labels: map[string]string{"managed-by": "dkt"},
	})
	if err != nil {
		return fmt.Errorf("volume create %s: %w", name, err)
	}
	return nil
}

func (s *sdkClient) RemoveVolume(ctx context.Context, name string, force bool) error {
	if err := s.api.VolumeRemove(ctx, name, force); err != nil {
		return fmt.Errorf("volume remove %s: %w", name, err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Diagnostics
// ---------------------------------------------------------------------------

func (s *sdkClient) Info(ctx context.Context) (*DiagnosticInfo, error) {
	info, err := s.api.Info(ctx)
	if err != nil {
		return nil, fmt.Errorf("docker info: %w", err)
	}

	return &DiagnosticInfo{
		ServerVersion:     info.ServerVersion,
		APIVersion:        s.api.ClientVersion(),
		OS:                info.OperatingSystem,
		Arch:              info.Architecture,
		KernelVersion:     info.KernelVersion,
		Driver:            info.Driver,
		Containers:        info.Containers,
		ContainersRunning: info.ContainersRunning,
		ContainersStopped: info.ContainersStopped,
		Images:            info.Images,
		MemoryLimit:       info.MemoryLimit,
		SwapLimit:         info.SwapLimit,
		CPUs:              info.NCPU,
		MemTotal:          info.MemTotal,
	}, nil
}

func (s *sdkClient) Close() error {
	return s.api.Close()
}
