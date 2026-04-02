package provision

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// LoadSpec reads a .dkt.yaml file and returns the parsed Spec.
func LoadSpec(path string) (*Spec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read spec %s: %w", path, err)
	}

	var spec Spec
	if err := yaml.Unmarshal(data, &spec); err != nil {
		return nil, fmt.Errorf("parse spec %s: %w", path, err)
	}

	return &spec, nil
}

// Validate checks a Spec for structural errors and returns all of them.
func Validate(spec *Spec) []string {
	var errs []string

	if spec.Version == "" {
		errs = append(errs, "missing required field: version")
	}
	if spec.Name == "" {
		errs = append(errs, "missing required field: name")
	}
	if len(spec.Services) == 0 {
		errs = append(errs, "no services defined")
	}

	for name, svc := range spec.Services {
		if svc.Image == "" {
			errs = append(errs, fmt.Sprintf("service %q: missing image", name))
		}
		for _, dep := range svc.DependsOn {
			if _, ok := spec.Services[dep]; !ok {
				errs = append(errs, fmt.Sprintf("service %q: depends_on %q not found in services", name, dep))
			}
		}
		for _, net := range svc.Networks {
			if len(spec.Networks) == 0 {
				errs = append(errs, fmt.Sprintf("service %q: references network %q but no networks defined", name, net))
				continue
			}
			if _, ok := spec.Networks[net]; !ok {
				errs = append(errs, fmt.Sprintf("service %q: network %q not defined", name, net))
			}
		}
		for _, vol := range svc.Volumes {
			// Named volumes (no / prefix) must be declared.
			src := volumeSource(vol)
			if src != "" && src[0] != '/' && src[0] != '.' {
				if _, ok := spec.Volumes[src]; !ok {
					errs = append(errs, fmt.Sprintf("service %q: volume %q not defined in volumes section", name, src))
				}
			}
		}
	}

	// Check for dependency cycles.
	if cycle := detectCycle(spec); cycle != "" {
		errs = append(errs, fmt.Sprintf("dependency cycle detected: %s", cycle))
	}

	return errs
}

// volumeSource extracts the source part from a "src:dst[:ro]" volume string.
func volumeSource(vol string) string {
	for i, c := range vol {
		if c == ':' {
			return vol[:i]
		}
	}
	return vol
}
