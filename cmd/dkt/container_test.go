package dkt_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/brunokazadi/dkt/internal/docker"
)

func TestContainerList_ReturnsAll(t *testing.T) {
	mock := &docker.MockClient{
		ListContainersFn: func(_ context.Context, opts docker.ListOptions) ([]docker.ContainerSummary, error) {
			all := []docker.ContainerSummary{
				{ID: "aaa111", Name: "web", State: "running", Image: "nginx:latest"},
				{ID: "bbb222", Name: "db", State: "exited", Image: "postgres:16"},
			}
			if !opts.All {
				return all[:1], nil // only running
			}
			return all, nil
		},
	}

	t.Run("running only", func(t *testing.T) {
		got, err := mock.ListContainers(context.Background(), docker.ListOptions{All: false})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 {
			t.Fatalf("want 1, got %d", len(got))
		}
		if got[0].State != "running" {
			t.Errorf("want running, got %s", got[0].State)
		}
	})

	t.Run("all containers", func(t *testing.T) {
		got, err := mock.ListContainers(context.Background(), docker.ListOptions{All: true})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 {
			t.Fatalf("want 2, got %d", len(got))
		}
	})
}

func TestContainerList_LabelFilter(t *testing.T) {
	mock := &docker.MockClient{
		ListContainersFn: func(_ context.Context, opts docker.ListOptions) ([]docker.ContainerSummary, error) {
			all := []docker.ContainerSummary{
				{ID: "aaa", Name: "web", Labels: map[string]string{"app": "frontend"}},
				{ID: "bbb", Name: "api", Labels: map[string]string{"app": "backend"}},
				{ID: "ccc", Name: "db", Labels: map[string]string{"app": "backend"}},
			}
			if len(opts.LabelFilters) == 0 {
				return all, nil
			}
			var filtered []docker.ContainerSummary
			for _, c := range all {
				match := true
				for k, v := range opts.LabelFilters {
					if c.Labels[k] != v {
						match = false
						break
					}
				}
				if match {
					filtered = append(filtered, c)
				}
			}
			return filtered, nil
		},
	}

	got, err := mock.ListContainers(context.Background(), docker.ListOptions{
		LabelFilters: map[string]string{"app": "backend"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 backend containers, got %d", len(got))
	}
}

func TestContainerStop_MultipleBatch(t *testing.T) {
	var stopped []string
	mock := &docker.MockClient{
		StopContainerFn: func(_ context.Context, id string, timeout int) error {
			if timeout != 10 {
				t.Errorf("expected timeout=10, got %d", timeout)
			}
			stopped = append(stopped, id)
			return nil
		},
	}

	for _, id := range []string{"web", "api", "worker"} {
		if err := mock.StopContainer(context.Background(), id, 10); err != nil {
			t.Fatalf("stop %s: %v", id, err)
		}
	}

	if len(stopped) != 3 {
		t.Fatalf("want 3 stopped, got %d", len(stopped))
	}
}

func TestContainerStop_Error(t *testing.T) {
	mock := &docker.MockClient{
		StopContainerFn: func(_ context.Context, id string, _ int) error {
			if id == "ghost" {
				return fmt.Errorf("no such container: ghost")
			}
			return nil
		},
	}

	err := mock.StopContainer(context.Background(), "ghost", 10)
	if err == nil {
		t.Fatal("expected error for missing container")
	}
}

func TestContainerRemove_ForceFlag(t *testing.T) {
	var calls []struct {
		id    string
		force bool
	}
	mock := &docker.MockClient{
		RemoveContainerFn: func(_ context.Context, id string, force bool) error {
			calls = append(calls, struct {
				id    string
				force bool
			}{id, force})
			return nil
		},
	}

	_ = mock.RemoveContainer(context.Background(), "running-ctr", true)
	_ = mock.RemoveContainer(context.Background(), "stopped-ctr", false)

	if len(calls) != 2 {
		t.Fatalf("want 2 calls, got %d", len(calls))
	}
	if !calls[0].force {
		t.Error("first call should be force=true")
	}
	if calls[1].force {
		t.Error("second call should be force=false")
	}
}

func TestContainerInspect_FullDetail(t *testing.T) {
	mock := &docker.MockClient{
		InspectContainerFn: func(_ context.Context, id string) (*docker.ContainerDetail, error) {
			return &docker.ContainerDetail{
				ContainerSummary: docker.ContainerSummary{
					ID:    "abc123456789",
					Name:  "my-api",
					Image: "myapp:latest",
					State: "running",
					Ports: []docker.PortBinding{
						{HostIP: "0.0.0.0", HostPort: "8080", Proto: "tcp", Target: 80},
					},
				},
				Env: []string{"PORT=8080", "DB_URL=postgres://localhost/db"},
				Mounts: []docker.Mount{
					{Type: "bind", Source: "/host/data", Destination: "/app/data", ReadOnly: false},
					{Type: "volume", Source: "pgdata", Destination: "/var/lib/postgresql", ReadOnly: true},
				},
				NetworkIDs: map[string]string{
					"bridge":  "172.17.0.2",
					"backend": "172.18.0.5",
				},
				Health: &docker.HealthStatus{
					Status:        "healthy",
					FailingStreak: 0,
					Log:           "HTTP 200 OK",
				},
			}, nil
		},
	}

	detail, err := mock.InspectContainer(context.Background(), "abc")
	if err != nil {
		t.Fatal(err)
	}

	// Container basics
	if detail.Name != "my-api" {
		t.Errorf("name: want my-api, got %s", detail.Name)
	}
	if detail.State != "running" {
		t.Errorf("state: want running, got %s", detail.State)
	}

	// Ports
	if len(detail.Ports) != 1 || detail.Ports[0].Target != 80 {
		t.Errorf("ports: want [{target:80}], got %+v", detail.Ports)
	}

	// Env
	if len(detail.Env) != 2 {
		t.Errorf("env: want 2 vars, got %d", len(detail.Env))
	}

	// Mounts
	if len(detail.Mounts) != 2 {
		t.Fatalf("mounts: want 2, got %d", len(detail.Mounts))
	}
	if !detail.Mounts[1].ReadOnly {
		t.Error("second mount should be read-only")
	}

	// Networks
	if len(detail.NetworkIDs) != 2 {
		t.Errorf("networks: want 2, got %d", len(detail.NetworkIDs))
	}
	if detail.NetworkIDs["backend"] != "172.18.0.5" {
		t.Errorf("backend IP: want 172.18.0.5, got %s", detail.NetworkIDs["backend"])
	}

	// Health
	if detail.Health == nil {
		t.Fatal("health should not be nil")
	}
	if detail.Health.Status != "healthy" {
		t.Errorf("health: want healthy, got %s", detail.Health.Status)
	}
}

func TestContainerInspect_NoHealth(t *testing.T) {
	mock := &docker.MockClient{
		InspectContainerFn: func(_ context.Context, _ string) (*docker.ContainerDetail, error) {
			return &docker.ContainerDetail{
				ContainerSummary: docker.ContainerSummary{
					ID: "xyz", Name: "simple", Image: "alpine", State: "running",
				},
				Health: nil,
			}, nil
		},
	}

	detail, err := mock.InspectContainer(context.Background(), "xyz")
	if err != nil {
		t.Fatal(err)
	}
	if detail.Health != nil {
		t.Error("health should be nil for containers without healthcheck")
	}
}
