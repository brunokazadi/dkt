// Package errors defines sentinel errors and helper constructors
// so that every dkt component returns consistent, actionable errors.
package errors

import "fmt"

// Sentinel errors — use errors.Is() to match these.
var (
	ErrDockerUnreachable = fmt.Errorf("docker daemon is not reachable")
	ErrContainerNotFound = fmt.Errorf("container not found")
	ErrSpecInvalid       = fmt.Errorf("environment spec is invalid")
	ErrSpecNotFound      = fmt.Errorf("environment spec file not found")
)

// Wrap adds context to an error while keeping the sentinel matchable.
func Wrap(sentinel error, detail string) error {
	return fmt.Errorf("%w: %s", sentinel, detail)
}
