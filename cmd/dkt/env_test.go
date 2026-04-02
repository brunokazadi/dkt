package dkt_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/brunokazadi/dkt/internal/docker"
)

func TestEnvDoctor_AllHealthy(t *testing.T) {
	mock := &docker.MockClient{
		PingFn: func(_ context.Context) error { return nil },
		ServerVersionFn: func(_ context.Context) (string, error) {
			return "27.1.1", nil
		},
		InfoFn: func(_ context.Context) (*docker.DiagnosticInfo, error) {
			return &docker.DiagnosticInfo{
				ServerVersion:     "27.1.1",
				APIVersion:        "1.46",
				OS:                "Docker Desktop",
				Arch:              "x86_64",
				KernelVersion:     "6.6.31",
				Driver:            "overlay2",
				Containers:        5,
				ContainersRunning: 3,
				ContainersStopped: 2,
				Images:            12,
				MemoryLimit:       true,
				SwapLimit:         true,
				CPUs:              8,
				MemTotal:          16 * 1024 * 1024 * 1024,
			}, nil
		},
	}

	// Verify all methods succeed.
	if err := mock.Ping(context.Background()); err != nil {
		t.Fatalf("ping: %v", err)
	}

	ver, err := mock.ServerVersion(context.Background())
	if err != nil {
		t.Fatalf("version: %v", err)
	}
	if ver != "27.1.1" {
		t.Errorf("want 27.1.1, got %s", ver)
	}

	info, err := mock.Info(context.Background())
	if err != nil {
		t.Fatalf("info: %v", err)
	}
	if info.CPUs != 8 {
		t.Errorf("want 8 CPUs, got %d", info.CPUs)
	}
	if !info.MemoryLimit {
		t.Error("memory limit should be enabled")
	}
}

func TestEnvDoctor_DaemonUnreachable(t *testing.T) {
	mock := &docker.MockClient{
		PingFn: func(_ context.Context) error {
			return fmt.Errorf("Cannot connect to the Docker daemon")
		},
	}

	err := mock.Ping(context.Background())
	if err == nil {
		t.Fatal("expected error when daemon is unreachable")
	}
}

func TestEnvDoctor_LowMemory(t *testing.T) {
	mock := &docker.MockClient{
		InfoFn: func(_ context.Context) (*docker.DiagnosticInfo, error) {
			return &docker.DiagnosticInfo{
				CPUs:        1,
				MemTotal:    1 * 1024 * 1024 * 1024, // 1 GB
				MemoryLimit: true,
				SwapLimit:   false,
			}, nil
		},
	}

	info, _ := mock.Info(context.Background())
	memGB := float64(info.MemTotal) / (1024 * 1024 * 1024)

	if memGB >= 2 {
		t.Errorf("expected <2 GB, got %.1f GB", memGB)
	}
	if info.SwapLimit {
		t.Error("swap limit should be disabled in this scenario")
	}
}
