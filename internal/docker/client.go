// Package docker provides a thin abstraction over the Docker Engine API.
//
// The Client interface defines the contract that the rest of dkt depends on.
// This makes it trivial to swap in a mock for testing, and isolates Cobra
// commands from low-level Docker SDK details.
package docker

import (
	"context"
	"io"
)

// ContainerSummary is a simplified view of a Docker container.
type ContainerSummary struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Image   string            `json:"image"`
	State   string            `json:"state"`  // running | exited | paused | …
	Status  string            `json:"status"` // human-readable, e.g. "Up 2 hours"
	Ports   []PortBinding     `json:"ports,omitempty"`
	Labels  map[string]string `json:"labels,omitempty"`
	Created int64             `json:"created"`
}

// PortBinding represents a single published port.
type PortBinding struct {
	HostIP   string `json:"host_ip"`
	HostPort string `json:"host_port"`
	Proto    string `json:"proto"`
	Target   uint16 `json:"target"`
}

// ContainerDetail holds the full inspect output in a structured form.
type ContainerDetail struct {
	ContainerSummary
	Env        []string          `json:"env"`
	Mounts     []Mount           `json:"mounts"`
	NetworkIDs map[string]string `json:"network_ids"` // network name → container IP
	Health     *HealthStatus     `json:"health,omitempty"`
}

// Mount describes a bind-mount or volume attached to a container.
type Mount struct {
	Type        string `json:"type"` // bind | volume | tmpfs
	Source      string `json:"source"`
	Destination string `json:"destination"`
	ReadOnly    bool   `json:"read_only"`
}

// HealthStatus holds Docker HEALTHCHECK results.
type HealthStatus struct {
	Status        string `json:"status"` // healthy | unhealthy | starting | none
	FailingStreak int    `json:"failing_streak"`
	Log           string `json:"log"` // last check output
}

// ListOptions controls filtering for container listing.
type ListOptions struct {
	All          bool
	LabelFilters map[string]string
}

// LogOptions controls log streaming / fetching.
type LogOptions struct {
	Follow     bool
	Since      string
	Until      string
	Tail       string
	Timestamps bool
}

// CreateContainerOptions holds everything needed to create a container.
type CreateContainerOptions struct {
	Name        string
	Image       string
	Env         []string            // KEY=VALUE pairs
	Ports       []PortMapping       // host:container port mappings
	Volumes     []VolumeMount       // volume/bind mounts
	Networks    []string            // network names to attach
	Command     []string            // override CMD
	Labels      map[string]string
	HealthCheck *HealthCheckConfig
}

// PortMapping describes a host-to-container port binding for creation.
type PortMapping struct {
	HostPort      string
	ContainerPort string
	Proto         string // tcp | udp, defaults to tcp
}

// VolumeMount describes a volume or bind mount for container creation.
type VolumeMount struct {
	Source   string // host path or volume name
	Target  string // container path
	ReadOnly bool
}

// HealthCheckConfig is used when creating containers with health checks.
type HealthCheckConfig struct {
	Test     []string
	Interval string
	Timeout  string
	Retries  int
}

// DiagnosticInfo holds system-level Docker information for env doctor.
type DiagnosticInfo struct {
	ServerVersion    string `json:"server_version"`
	APIVersion       string `json:"api_version"`
	OS               string `json:"os"`
	Arch             string `json:"arch"`
	KernelVersion    string `json:"kernel_version"`
	Driver           string `json:"storage_driver"`
	Containers       int    `json:"containers"`
	ContainersRunning int   `json:"containers_running"`
	ContainersStopped int   `json:"containers_stopped"`
	Images           int    `json:"images"`
	MemoryLimit      bool   `json:"memory_limit"`
	SwapLimit        bool   `json:"swap_limit"`
	CPUs             int    `json:"cpus"`
	MemTotal         int64  `json:"mem_total_bytes"`
}

// Client defines the operations dkt needs from Docker.
// Every method takes a context so callers can set timeouts / cancel.
type Client interface {
	// Lifecycle
	Ping(ctx context.Context) error
	ServerVersion(ctx context.Context) (string, error)

	// Diagnostics
	Info(ctx context.Context) (*DiagnosticInfo, error)

	// Containers
	CreateContainer(ctx context.Context, opts CreateContainerOptions) (string, error) // returns container ID
	StartContainer(ctx context.Context, id string) error
	ListContainers(ctx context.Context, opts ListOptions) ([]ContainerSummary, error)
	InspectContainer(ctx context.Context, id string) (*ContainerDetail, error)
	StopContainer(ctx context.Context, id string, timeoutSec int) error
	RemoveContainer(ctx context.Context, id string, force bool) error

	// Logs
	ContainerLogs(ctx context.Context, id string, opts LogOptions) (io.ReadCloser, error)

	// Images
	PullImage(ctx context.Context, ref string) error

	// Networks
	CreateNetwork(ctx context.Context, name string, driver string) (string, error) // returns network ID
	RemoveNetwork(ctx context.Context, name string) error
	ConnectNetwork(ctx context.Context, networkName string, containerID string) error

	// Volumes
	CreateVolume(ctx context.Context, name string, driver string) error
	RemoveVolume(ctx context.Context, name string, force bool) error

	// Cleanup
	Close() error
}
