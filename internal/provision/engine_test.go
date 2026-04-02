package provision_test

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"github.com/brunokazadi/dkt/internal/docker"
	"github.com/brunokazadi/dkt/internal/provision"
	"github.com/brunokazadi/dkt/internal/ui"
)

func TestEngine_Up_FullLifecycle(t *testing.T) {
	// Suppress UI output during tests.
	var buf bytes.Buffer
	ui.SetWriter(&buf)
	ui.SetFormat("text")
	defer ui.SetWriter(nil)

	var createdContainers []string
	var startedContainers []string
	var createdNetworks []string
	var createdVolumes []string
	var connectedNetworks []struct{ net, ctr string }

	mock := &docker.MockClient{
		PullImageFn: func(_ context.Context, ref string) error {
			return nil // simulate successful pull
		},
		CreateNetworkFn: func(_ context.Context, name string, driver string) (string, error) {
			createdNetworks = append(createdNetworks, name)
			return "net-" + name, nil
		},
		CreateVolumeFn: func(_ context.Context, name string, driver string) error {
			createdVolumes = append(createdVolumes, name)
			return nil
		},
		RemoveContainerFn: func(_ context.Context, id string, force bool) error {
			return fmt.Errorf("not found") // expected for cleanup of old containers
		},
		CreateContainerFn: func(_ context.Context, opts docker.CreateContainerOptions) (string, error) {
			createdContainers = append(createdContainers, opts.Name)
			return "id-" + opts.Name, nil
		},
		StartContainerFn: func(_ context.Context, id string) error {
			startedContainers = append(startedContainers, id)
			return nil
		},
		ConnectNetworkFn: func(_ context.Context, networkName string, containerID string) error {
			connectedNetworks = append(connectedNetworks, struct{ net, ctr string }{networkName, containerID})
			return nil
		},
	}

	spec := &provision.Spec{
		Version: "1",
		Name:    "test-env",
		Services: map[string]provision.Service{
			"web": {
				Image:     "nginx:latest",
				Ports:     []string{"8080:80"},
				Networks:  []string{"frontend"},
				DependsOn: []string{"api"},
			},
			"api": {
				Image:     "myapp:v1",
				Env:       map[string]string{"PORT": "3000"},
				Networks:  []string{"frontend", "backend"},
				DependsOn: []string{"db"},
			},
			"db": {
				Image:    "postgres:16",
				Volumes:  []string{"pgdata:/var/lib/postgresql/data"},
				Networks: []string{"backend"},
			},
		},
		Networks: map[string]provision.Network{
			"frontend": {Driver: "bridge"},
			"backend":  {Driver: "bridge"},
		},
		Volumes: map[string]provision.Volume{
			"pgdata": {Driver: "local"},
		},
	}

	engine := provision.NewEngine(mock, spec)
	err := engine.Up(context.Background(), false)
	if err != nil {
		t.Fatalf("Up failed: %v", err)
	}

	// Verify networks were created.
	if len(createdNetworks) != 2 {
		t.Errorf("want 2 networks created, got %d: %v", len(createdNetworks), createdNetworks)
	}

	// Verify volume was created.
	if len(createdVolumes) != 1 {
		t.Errorf("want 1 volume created, got %d", len(createdVolumes))
	}

	// Verify containers created in dependency order: db -> api -> web.
	if len(createdContainers) != 3 {
		t.Fatalf("want 3 containers, got %d: %v", len(createdContainers), createdContainers)
	}

	indexOf := make(map[string]int)
	for i, name := range createdContainers {
		indexOf[name] = i
	}

	if indexOf["test-env_db"] > indexOf["test-env_api"] {
		t.Error("db should be created before api")
	}
	if indexOf["test-env_api"] > indexOf["test-env_web"] {
		t.Error("api should be created before web")
	}

	// Verify all containers were started.
	if len(startedContainers) != 3 {
		t.Errorf("want 3 started, got %d", len(startedContainers))
	}

	// Verify network connections.
	if len(connectedNetworks) < 4 {
		t.Errorf("want at least 4 network connections, got %d", len(connectedNetworks))
	}
}

func TestEngine_Up_RollbackOnFailure(t *testing.T) {
	var buf bytes.Buffer
	ui.SetWriter(&buf)
	ui.SetFormat("text")
	defer ui.SetWriter(nil)

	var started []string
	var stopped []string

	mock := &docker.MockClient{
		PullImageFn:     func(_ context.Context, _ string) error { return nil },
		CreateNetworkFn: func(_ context.Context, _ string, _ string) (string, error) { return "net-id", nil },
		RemoveContainerFn: func(_ context.Context, _ string, _ bool) error {
			return fmt.Errorf("not found")
		},
		CreateContainerFn: func(_ context.Context, opts docker.CreateContainerOptions) (string, error) {
			// Fail on the "api" container.
			if opts.Name == "fail-env_api" {
				return "", fmt.Errorf("image not found: myapp:broken")
			}
			return "id-" + opts.Name, nil
		},
		StartContainerFn: func(_ context.Context, id string) error {
			started = append(started, id)
			return nil
		},
		StopContainerFn: func(_ context.Context, id string, _ int) error {
			stopped = append(stopped, id)
			return nil
		},
	}

	spec := &provision.Spec{
		Version: "1",
		Name:    "fail-env",
		Services: map[string]provision.Service{
			"web": {Image: "nginx", DependsOn: []string{"api"}},
			"api": {Image: "myapp:broken", DependsOn: []string{"db"}},
			"db":  {Image: "postgres:16"},
		},
		Networks: map[string]provision.Network{"backend": {Driver: "bridge"}},
	}

	engine := provision.NewEngine(mock, spec)
	err := engine.Up(context.Background(), false)
	if err == nil {
		t.Fatal("expected Up to fail")
	}

	// db should have been started then rolled back.
	if len(started) != 1 {
		t.Errorf("want 1 started (db only), got %d: %v", len(started), started)
	}
	if len(stopped) != 1 {
		t.Errorf("want 1 stopped (rollback db), got %d: %v", len(stopped), stopped)
	}
}

func TestEngine_Down(t *testing.T) {
	var buf bytes.Buffer
	ui.SetWriter(&buf)
	ui.SetFormat("text")
	defer ui.SetWriter(nil)

	var stoppedOrder []string
	var removedNetworks []string
	var removedVolumes []string

	mock := &docker.MockClient{
		StopContainerFn: func(_ context.Context, id string, _ int) error {
			stoppedOrder = append(stoppedOrder, id)
			return nil
		},
		RemoveContainerFn: func(_ context.Context, _ string, _ bool) error {
			return nil
		},
		RemoveNetworkFn: func(_ context.Context, name string) error {
			removedNetworks = append(removedNetworks, name)
			return nil
		},
		RemoveVolumeFn: func(_ context.Context, name string, _ bool) error {
			removedVolumes = append(removedVolumes, name)
			return nil
		},
	}

	spec := &provision.Spec{
		Version: "1",
		Name:    "down-test",
		Services: map[string]provision.Service{
			"web": {Image: "nginx", DependsOn: []string{"api"}},
			"api": {Image: "myapp", DependsOn: []string{"db"}},
			"db":  {Image: "postgres"},
		},
		Networks: map[string]provision.Network{"net": {}},
		Volumes:  map[string]provision.Volume{"data": {}},
	}

	engine := provision.NewEngine(mock, spec)
	err := engine.Down(context.Background(), true)
	if err != nil {
		t.Fatalf("Down failed: %v", err)
	}

	// Should stop in reverse order: web -> api -> db.
	if len(stoppedOrder) != 3 {
		t.Fatalf("want 3 stopped, got %d", len(stoppedOrder))
	}

	indexOf := make(map[string]int)
	for i, name := range stoppedOrder {
		indexOf[name] = i
	}
	if indexOf["down-test_web"] > indexOf["down-test_api"] {
		t.Error("web should stop before api")
	}
	if indexOf["down-test_api"] > indexOf["down-test_db"] {
		t.Error("api should stop before db")
	}

	// Verify cleanup.
	if len(removedNetworks) != 1 {
		t.Errorf("want 1 network removed, got %d", len(removedNetworks))
	}
	if len(removedVolumes) != 1 {
		t.Errorf("want 1 volume removed, got %d", len(removedVolumes))
	}
}

func TestEngine_ContainerLabels(t *testing.T) {
	var buf bytes.Buffer
	ui.SetWriter(&buf)
	ui.SetFormat("text")
	defer ui.SetWriter(nil)

	var capturedLabels map[string]string

	mock := &docker.MockClient{
		PullImageFn:     func(_ context.Context, _ string) error { return nil },
		RemoveContainerFn: func(_ context.Context, _ string, _ bool) error { return fmt.Errorf("nope") },
		CreateContainerFn: func(_ context.Context, opts docker.CreateContainerOptions) (string, error) {
			capturedLabels = opts.Labels
			return "test-id", nil
		},
		StartContainerFn: func(_ context.Context, _ string) error { return nil },
	}

	spec := &provision.Spec{
		Version: "1",
		Name:    "label-test",
		Services: map[string]provision.Service{
			"web": {
				Image:  "nginx",
				Labels: map[string]string{"custom": "value"},
			},
		},
	}

	engine := provision.NewEngine(mock, spec)
	_ = engine.Up(context.Background(), false)

	// Verify dkt management labels.
	if capturedLabels["managed-by"] != "dkt" {
		t.Errorf("want managed-by=dkt, got %q", capturedLabels["managed-by"])
	}
	if capturedLabels["dkt.environment"] != "label-test" {
		t.Errorf("want dkt.environment=label-test, got %q", capturedLabels["dkt.environment"])
	}
	if capturedLabels["dkt.service"] != "web" {
		t.Errorf("want dkt.service=web, got %q", capturedLabels["dkt.service"])
	}
	if capturedLabels["custom"] != "value" {
		t.Errorf("want custom=value, got %q", capturedLabels["custom"])
	}
}
