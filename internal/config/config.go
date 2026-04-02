// Package config provides helpers that bridge Viper configuration
// with the internal packages (docker client, output format, etc.).
package config

import (
	"fmt"

	"github.com/spf13/viper"

	"github.com/brunokazadi/dkt/internal/docker"
	"github.com/brunokazadi/dkt/internal/ui"
)

// InitOutput reads the --output flag from Viper and sets the UI format.
func InitOutput() {
	ui.SetFormat(viper.GetString("output"))
}

// DockerClient creates a docker.Client using the resolved docker_host.
// Callers must defer client.Close().
func DockerClient() (docker.Client, error) {
	host := viper.GetString("docker_host")
	c, err := docker.New(host)
	if err != nil {
		return nil, fmt.Errorf("failed to create Docker client: %w", err)
	}
	return c, nil
}
