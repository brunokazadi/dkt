package docker_test

import (
	"context"
	"errors"
	"testing"

	"github.com/brunokazadi/dkt/internal/docker"
)

func TestMockClient_Ping(t *testing.T) {
	t.Run("default returns nil", func(t *testing.T) {
		m := &docker.MockClient{}
		if err := m.Ping(context.Background()); err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
	})

	t.Run("custom function is called", func(t *testing.T) {
		want := errors.New("connection refused")
		m := &docker.MockClient{
			PingFn: func(ctx context.Context) error { return want },
		}
		got := m.Ping(context.Background())
		if !errors.Is(got, want) {
			t.Fatalf("expected %v, got %v", want, got)
		}
	})
}

func TestMockClient_ListContainers(t *testing.T) {
	t.Run("returns injected containers", func(t *testing.T) {
		expected := []docker.ContainerSummary{
			{ID: "abc123", Name: "web", Image: "nginx:latest", State: "running"},
			{ID: "def456", Name: "db", Image: "postgres:16", State: "running"},
		}

		m := &docker.MockClient{
			ListContainersFn: func(ctx context.Context, opts docker.ListOptions) ([]docker.ContainerSummary, error) {
				return expected, nil
			},
		}

		got, err := m.ListContainers(context.Background(), docker.ListOptions{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != len(expected) {
			t.Fatalf("expected %d containers, got %d", len(expected), len(got))
		}
		if got[0].Name != "web" {
			t.Errorf("expected first container name 'web', got %q", got[0].Name)
		}
	})
}

func TestMockClient_ServerVersion(t *testing.T) {
	m := &docker.MockClient{}
	v, err := m.ServerVersion(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if v != "mock-27.0.0" {
		t.Errorf("expected mock version, got %q", v)
	}
}

func TestMockClient_Info_Default(t *testing.T) {
	m := &docker.MockClient{}
	info, err := m.Info(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.CPUs != 4 {
		t.Errorf("default CPUs: want 4, got %d", info.CPUs)
	}
	if info.Driver != "overlay2" {
		t.Errorf("default driver: want overlay2, got %s", info.Driver)
	}
}

func TestMockClient_Info_Custom(t *testing.T) {
	m := &docker.MockClient{
		InfoFn: func(_ context.Context) (*docker.DiagnosticInfo, error) {
			return &docker.DiagnosticInfo{
				CPUs:     16,
				MemTotal: 32 * 1024 * 1024 * 1024,
				OS:       "Ubuntu 24.04",
			}, nil
		},
	}
	info, err := m.Info(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.CPUs != 16 {
		t.Errorf("want 16 CPUs, got %d", info.CPUs)
	}
	if info.OS != "Ubuntu 24.04" {
		t.Errorf("want Ubuntu 24.04, got %s", info.OS)
	}
}

func TestMockClient_Close(t *testing.T) {
	m := &docker.MockClient{}
	if err := m.Close(); err != nil {
		t.Errorf("Close should return nil, got %v", err)
	}
}
