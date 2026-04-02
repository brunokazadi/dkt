// Package provision defines the declarative environment spec format
// and the engine that reconciles specs against a running Docker host.
package provision

// Spec is the top-level structure of a .dkt.yaml file.
type Spec struct {
	Version  string              `yaml:"version" json:"version"`   // e.g. "1"
	Name     string              `yaml:"name"    json:"name"`      // environment name
	Services map[string]Service  `yaml:"services" json:"services"` // keyed by service name
	Networks map[string]Network  `yaml:"networks,omitempty" json:"networks,omitempty"`
	Volumes  map[string]Volume   `yaml:"volumes,omitempty"  json:"volumes,omitempty"`
}

// Service describes a single container to provision.
type Service struct {
	Image       string            `yaml:"image"                json:"image"`
	Ports       []string          `yaml:"ports,omitempty"      json:"ports,omitempty"`       // "host:container"
	Env         map[string]string `yaml:"env,omitempty"        json:"env,omitempty"`
	EnvFile     string            `yaml:"env_file,omitempty"   json:"env_file,omitempty"`
	Volumes     []string          `yaml:"volumes,omitempty"    json:"volumes,omitempty"`      // "src:dst[:ro]"
	Networks    []string          `yaml:"networks,omitempty"   json:"networks,omitempty"`
	DependsOn   []string          `yaml:"depends_on,omitempty" json:"depends_on,omitempty"`
	HealthCheck *HealthCheck      `yaml:"healthcheck,omitempty" json:"healthcheck,omitempty"`
	Command     []string          `yaml:"command,omitempty"    json:"command,omitempty"`
	Labels      map[string]string `yaml:"labels,omitempty"     json:"labels,omitempty"`
}

// HealthCheck mirrors Docker's HEALTHCHECK instruction.
type HealthCheck struct {
	Test     []string `yaml:"test"                  json:"test"`                  // ["CMD", "curl", …]
	Interval string   `yaml:"interval,omitempty"    json:"interval,omitempty"`    // e.g. "10s"
	Timeout  string   `yaml:"timeout,omitempty"     json:"timeout,omitempty"`
	Retries  int      `yaml:"retries,omitempty"     json:"retries,omitempty"`
}

// Network defines a Docker network to create.
type Network struct {
	Driver string `yaml:"driver,omitempty" json:"driver,omitempty"` // bridge | overlay | …
}

// Volume defines a named Docker volume.
type Volume struct {
	Driver string `yaml:"driver,omitempty" json:"driver,omitempty"`
}
