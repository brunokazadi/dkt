package docker

import (
	"context"
	"io"
)

// Ensure MockClient satisfies the Client interface at compile time.
var _ Client = (*MockClient)(nil)

// MockClient is a test double. Each field is a function you can override
// per-test; if left nil the method returns a zero value and no error.
type MockClient struct {
	PingFn             func(ctx context.Context) error
	ServerVersionFn    func(ctx context.Context) (string, error)
	InfoFn             func(ctx context.Context) (*DiagnosticInfo, error)
	CreateContainerFn  func(ctx context.Context, opts CreateContainerOptions) (string, error)
	StartContainerFn   func(ctx context.Context, id string) error
	ListContainersFn   func(ctx context.Context, opts ListOptions) ([]ContainerSummary, error)
	InspectContainerFn func(ctx context.Context, id string) (*ContainerDetail, error)
	StopContainerFn    func(ctx context.Context, id string, timeoutSec int) error
	RemoveContainerFn  func(ctx context.Context, id string, force bool) error
	ContainerLogsFn    func(ctx context.Context, id string, opts LogOptions) (io.ReadCloser, error)
	PullImageFn        func(ctx context.Context, ref string) error
	CreateNetworkFn    func(ctx context.Context, name string, driver string) (string, error)
	RemoveNetworkFn    func(ctx context.Context, name string) error
	ConnectNetworkFn   func(ctx context.Context, networkName string, containerID string) error
	CreateVolumeFn     func(ctx context.Context, name string, driver string) error
	RemoveVolumeFn     func(ctx context.Context, name string, force bool) error
}

func (m *MockClient) Ping(ctx context.Context) error {
	if m.PingFn != nil {
		return m.PingFn(ctx)
	}
	return nil
}

func (m *MockClient) ServerVersion(ctx context.Context) (string, error) {
	if m.ServerVersionFn != nil {
		return m.ServerVersionFn(ctx)
	}
	return "mock-27.0.0", nil
}

func (m *MockClient) Info(ctx context.Context) (*DiagnosticInfo, error) {
	if m.InfoFn != nil {
		return m.InfoFn(ctx)
	}
	return &DiagnosticInfo{
		ServerVersion:     "mock-27.0.0",
		APIVersion:        "1.46",
		OS:                "Mock Linux",
		Arch:              "x86_64",
		KernelVersion:     "6.5.0-mock",
		Driver:            "overlay2",
		Containers:        3,
		ContainersRunning: 2,
		ContainersStopped: 1,
		Images:            10,
		MemoryLimit:       true,
		SwapLimit:         true,
		CPUs:              4,
		MemTotal:          8 * 1024 * 1024 * 1024,
	}, nil
}

func (m *MockClient) CreateContainer(ctx context.Context, opts CreateContainerOptions) (string, error) {
	if m.CreateContainerFn != nil {
		return m.CreateContainerFn(ctx, opts)
	}
	return "mock-container-id", nil
}

func (m *MockClient) StartContainer(ctx context.Context, id string) error {
	if m.StartContainerFn != nil {
		return m.StartContainerFn(ctx, id)
	}
	return nil
}

func (m *MockClient) ListContainers(ctx context.Context, opts ListOptions) ([]ContainerSummary, error) {
	if m.ListContainersFn != nil {
		return m.ListContainersFn(ctx, opts)
	}
	return nil, nil
}

func (m *MockClient) InspectContainer(ctx context.Context, id string) (*ContainerDetail, error) {
	if m.InspectContainerFn != nil {
		return m.InspectContainerFn(ctx, id)
	}
	return &ContainerDetail{}, nil
}

func (m *MockClient) StopContainer(ctx context.Context, id string, timeoutSec int) error {
	if m.StopContainerFn != nil {
		return m.StopContainerFn(ctx, id, timeoutSec)
	}
	return nil
}

func (m *MockClient) RemoveContainer(ctx context.Context, id string, force bool) error {
	if m.RemoveContainerFn != nil {
		return m.RemoveContainerFn(ctx, id, force)
	}
	return nil
}

func (m *MockClient) ContainerLogs(ctx context.Context, id string, opts LogOptions) (io.ReadCloser, error) {
	if m.ContainerLogsFn != nil {
		return m.ContainerLogsFn(ctx, id, opts)
	}
	return io.NopCloser(nil), nil
}

func (m *MockClient) PullImage(ctx context.Context, ref string) error {
	if m.PullImageFn != nil {
		return m.PullImageFn(ctx, ref)
	}
	return nil
}

func (m *MockClient) CreateNetwork(ctx context.Context, name string, driver string) (string, error) {
	if m.CreateNetworkFn != nil {
		return m.CreateNetworkFn(ctx, name, driver)
	}
	return "mock-network-id", nil
}

func (m *MockClient) RemoveNetwork(ctx context.Context, name string) error {
	if m.RemoveNetworkFn != nil {
		return m.RemoveNetworkFn(ctx, name)
	}
	return nil
}

func (m *MockClient) ConnectNetwork(ctx context.Context, networkName string, containerID string) error {
	if m.ConnectNetworkFn != nil {
		return m.ConnectNetworkFn(ctx, networkName, containerID)
	}
	return nil
}

func (m *MockClient) CreateVolume(ctx context.Context, name string, driver string) error {
	if m.CreateVolumeFn != nil {
		return m.CreateVolumeFn(ctx, name, driver)
	}
	return nil
}

func (m *MockClient) RemoveVolume(ctx context.Context, name string, force bool) error {
	if m.RemoveVolumeFn != nil {
		return m.RemoveVolumeFn(ctx, name, force)
	}
	return nil
}

func (m *MockClient) Close() error { return nil }
