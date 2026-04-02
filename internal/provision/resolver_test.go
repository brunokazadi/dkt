package provision_test

import (
	"strings"
	"testing"

	"github.com/brunokazadi/dkt/internal/provision"
)

// ---------------------------------------------------------------------------
// Dependency resolver tests
// ---------------------------------------------------------------------------

func TestResolveOrder_NoDeps(t *testing.T) {
	spec := &provision.Spec{
		Services: map[string]provision.Service{
			"web": {Image: "nginx"},
			"api": {Image: "myapp"},
			"db":  {Image: "postgres"},
		},
	}

	order, err := provision.ResolveOrder(spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(order) != 3 {
		t.Fatalf("want 3 services in order, got %d", len(order))
	}
}

func TestResolveOrder_LinearChain(t *testing.T) {
	spec := &provision.Spec{
		Services: map[string]provision.Service{
			"web": {Image: "nginx", DependsOn: []string{"api"}},
			"api": {Image: "myapp", DependsOn: []string{"db"}},
			"db":  {Image: "postgres"},
		},
	}

	order, err := provision.ResolveOrder(spec)
	if err != nil {
		t.Fatal(err)
	}

	// db must come before api, api before web.
	indexOf := make(map[string]int)
	for i, name := range order {
		indexOf[name] = i
	}

	if indexOf["db"] > indexOf["api"] {
		t.Errorf("db (%d) should come before api (%d)", indexOf["db"], indexOf["api"])
	}
	if indexOf["api"] > indexOf["web"] {
		t.Errorf("api (%d) should come before web (%d)", indexOf["api"], indexOf["web"])
	}
}

func TestResolveOrder_Diamond(t *testing.T) {
	// Classic diamond: web depends on api and worker, both depend on db.
	spec := &provision.Spec{
		Services: map[string]provision.Service{
			"web":    {Image: "nginx", DependsOn: []string{"api", "worker"}},
			"api":    {Image: "api", DependsOn: []string{"db"}},
			"worker": {Image: "worker", DependsOn: []string{"db"}},
			"db":     {Image: "postgres"},
		},
	}

	order, err := provision.ResolveOrder(spec)
	if err != nil {
		t.Fatal(err)
	}

	indexOf := make(map[string]int)
	for i, name := range order {
		indexOf[name] = i
	}

	if indexOf["db"] > indexOf["api"] {
		t.Error("db should come before api")
	}
	if indexOf["db"] > indexOf["worker"] {
		t.Error("db should come before worker")
	}
	if indexOf["api"] > indexOf["web"] {
		t.Error("api should come before web")
	}
	if indexOf["worker"] > indexOf["web"] {
		t.Error("worker should come before web")
	}
}

func TestResolveOrder_Cycle(t *testing.T) {
	spec := &provision.Spec{
		Services: map[string]provision.Service{
			"a": {Image: "a", DependsOn: []string{"b"}},
			"b": {Image: "b", DependsOn: []string{"c"}},
			"c": {Image: "c", DependsOn: []string{"a"}},
		},
	}

	_, err := provision.ResolveOrder(spec)
	if err == nil {
		t.Fatal("expected cycle error")
	}
	if !strings.Contains(err.Error(), "cycle") {
		t.Errorf("error should mention cycle: %v", err)
	}
}

func TestReverseOrder(t *testing.T) {
	spec := &provision.Spec{
		Services: map[string]provision.Service{
			"web": {Image: "nginx", DependsOn: []string{"api"}},
			"api": {Image: "myapp", DependsOn: []string{"db"}},
			"db":  {Image: "postgres"},
		},
	}

	rev, err := provision.ReverseOrder(spec)
	if err != nil {
		t.Fatal(err)
	}

	// Reverse should be: web, api, db (tear down dependents first).
	indexOf := make(map[string]int)
	for i, name := range rev {
		indexOf[name] = i
	}

	if indexOf["web"] > indexOf["api"] {
		t.Error("web should be torn down before api")
	}
	if indexOf["api"] > indexOf["db"] {
		t.Error("api should be torn down before db")
	}
}

// ---------------------------------------------------------------------------
// Validation tests
// ---------------------------------------------------------------------------

func TestValidate_Valid(t *testing.T) {
	spec := &provision.Spec{
		Version: "1",
		Name:    "test",
		Services: map[string]provision.Service{
			"web": {Image: "nginx", Networks: []string{"frontend"}, DependsOn: []string{"api"}},
			"api": {Image: "myapp", Networks: []string{"frontend", "backend"}},
		},
		Networks: map[string]provision.Network{
			"frontend": {Driver: "bridge"},
			"backend":  {Driver: "bridge"},
		},
	}

	errs := provision.Validate(spec)
	if len(errs) != 0 {
		t.Errorf("expected no errors, got: %v", errs)
	}
}

func TestValidate_MissingVersion(t *testing.T) {
	spec := &provision.Spec{
		Name:     "test",
		Services: map[string]provision.Service{"app": {Image: "alpine"}},
	}

	errs := provision.Validate(spec)
	if !containsError(errs, "missing required field: version") {
		t.Errorf("expected version error, got: %v", errs)
	}
}

func TestValidate_MissingImage(t *testing.T) {
	spec := &provision.Spec{
		Version:  "1",
		Name:     "test",
		Services: map[string]provision.Service{"broken": {Ports: []string{"80:80"}}},
	}

	errs := provision.Validate(spec)
	if !containsError(errs, "missing image") {
		t.Errorf("expected image error, got: %v", errs)
	}
}

func TestValidate_BrokenDependsOn(t *testing.T) {
	spec := &provision.Spec{
		Version: "1",
		Name:    "test",
		Services: map[string]provision.Service{
			"web": {Image: "nginx", DependsOn: []string{"ghost"}},
		},
	}

	errs := provision.Validate(spec)
	if !containsError(errs, "depends_on") {
		t.Errorf("expected depends_on error, got: %v", errs)
	}
}

func TestValidate_BrokenNetwork(t *testing.T) {
	spec := &provision.Spec{
		Version: "1",
		Name:    "test",
		Services: map[string]provision.Service{
			"web": {Image: "nginx", Networks: []string{"nonexistent"}},
		},
		Networks: map[string]provision.Network{},
	}

	errs := provision.Validate(spec)
	if !containsError(errs, "network") {
		t.Errorf("expected network error, got: %v", errs)
	}
}

func TestValidate_Cycle(t *testing.T) {
	spec := &provision.Spec{
		Version: "1",
		Name:    "test",
		Services: map[string]provision.Service{
			"a": {Image: "a", DependsOn: []string{"b"}},
			"b": {Image: "b", DependsOn: []string{"a"}},
		},
	}

	errs := provision.Validate(spec)
	if !containsError(errs, "cycle") {
		t.Errorf("expected cycle error, got: %v", errs)
	}
}

func TestValidate_NoServices(t *testing.T) {
	spec := &provision.Spec{
		Version:  "1",
		Name:     "test",
		Services: map[string]provision.Service{},
	}

	errs := provision.Validate(spec)
	if !containsError(errs, "no services") {
		t.Errorf("expected no services error, got: %v", errs)
	}
}

func containsError(errs []string, substr string) bool {
	for _, e := range errs {
		if strings.Contains(strings.ToLower(e), strings.ToLower(substr)) {
			return true
		}
	}
	return false
}
