package provision

import "fmt"

// ResolveOrder returns service names in dependency-safe start order.
// Services with no dependencies come first. If A depends on B, B appears
// before A. Returns an error if there's a cycle.
func ResolveOrder(spec *Spec) ([]string, error) {
	// Build adjacency list: service -> services it depends on.
	graph := make(map[string][]string)
	for name, svc := range spec.Services {
		graph[name] = svc.DependsOn
	}

	// Kahn's algorithm for topological sort.
	// Count in-degrees (how many things depend on me is not what we want —
	// we want how many things I depend on).
	inDegree := make(map[string]int)
	for name := range graph {
		if _, ok := inDegree[name]; !ok {
			inDegree[name] = 0
		}
		for _, dep := range graph[name] {
			inDegree[dep] += 0 // ensure dep exists in map
			_ = inDegree[dep]  // no-op, but we need forward refs
		}
	}

	// Actually: in-degree = number of dependencies each service has.
	// Wait — Kahn's for dependency order: if A depends on B, there's an
	// edge B -> A (B must come before A). In-degree of A = len(A.DependsOn).
	for name, deps := range graph {
		inDegree[name] = len(deps)
	}

	// Seed queue with services that have no dependencies.
	var queue []string
	for name, deg := range inDegree {
		if deg == 0 {
			queue = append(queue, name)
		}
	}

	// Reverse adjacency: who depends on me?
	dependents := make(map[string][]string)
	for name, deps := range graph {
		for _, dep := range deps {
			dependents[dep] = append(dependents[dep], name)
		}
	}

	var order []string
	for len(queue) > 0 {
		// Pop.
		node := queue[0]
		queue = queue[1:]
		order = append(order, node)

		// Reduce in-degree of dependents.
		for _, child := range dependents[node] {
			inDegree[child]--
			if inDegree[child] == 0 {
				queue = append(queue, child)
			}
		}
	}

	if len(order) != len(graph) {
		return nil, fmt.Errorf("dependency cycle detected: resolved %d of %d services", len(order), len(graph))
	}

	return order, nil
}

// ReverseOrder returns the reverse of ResolveOrder (tear-down order).
func ReverseOrder(spec *Spec) ([]string, error) {
	order, err := ResolveOrder(spec)
	if err != nil {
		return nil, err
	}
	reversed := make([]string, len(order))
	for i, name := range order {
		reversed[len(order)-1-i] = name
	}
	return reversed, nil
}

// detectCycle does a DFS-based cycle check and returns a descriptive string
// if a cycle is found, or empty string if the graph is acyclic.
func detectCycle(spec *Spec) string {
	const (
		white = 0 // unvisited
		gray  = 1 // in current path
		black = 2 // fully explored
	)

	colors := make(map[string]int)
	parent := make(map[string]string)

	var dfs func(node string) string
	dfs = func(node string) string {
		colors[node] = gray
		svc, ok := spec.Services[node]
		if !ok {
			return ""
		}
		for _, dep := range svc.DependsOn {
			if colors[dep] == gray {
				// Found cycle — reconstruct path.
				return fmt.Sprintf("%s -> %s", dep, node)
			}
			if colors[dep] == white {
				parent[dep] = node
				if cycle := dfs(dep); cycle != "" {
					return cycle
				}
			}
		}
		colors[node] = black
		return ""
	}

	for name := range spec.Services {
		if colors[name] == white {
			if cycle := dfs(name); cycle != "" {
				return cycle
			}
		}
	}
	return ""
}
