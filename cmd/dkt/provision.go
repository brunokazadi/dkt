package dkt

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/brunokazadi/dkt/internal/config"
	"github.com/brunokazadi/dkt/internal/provision"
	"github.com/brunokazadi/dkt/internal/ui"
)

func provisionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "provision",
		Aliases: []string{"prov"},
		Short:   "Provision development environments from a spec file",
		Long: `Read a declarative YAML environment spec (.dkt.yaml) and
provision the full stack — pulling images, creating networks,
starting containers, running health checks, and seeding data.`,
	}

	cmd.AddCommand(provisionUpCmd())
	cmd.AddCommand(provisionDownCmd())
	cmd.AddCommand(provisionStatusCmd())
	cmd.AddCommand(provisionValidateCmd())

	return cmd
}

// --- validate ----------------------------------------------------------------

func provisionValidateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "validate",
		Short: "Validate a .dkt.yaml spec without applying it",
		RunE:  runProvisionValidate,
	}
	cmd.Flags().StringP("file", "f", ".dkt.yaml", "path to the environment spec file")
	return cmd
}

func runProvisionValidate(cmd *cobra.Command, _ []string) error {
	config.InitOutput()
	specFile, _ := cmd.Flags().GetString("file")

	spec, err := provision.LoadSpec(specFile)
	if err != nil {
		return err
	}

	errs := provision.Validate(spec)

	if ui.IsJSON() {
		return ui.JSON(map[string]any{
			"file":     specFile,
			"valid":    len(errs) == 0,
			"errors":   errs,
			"services": len(spec.Services),
		})
	}

	if len(errs) > 0 {
		ui.Fail("Validation failed for %s:", specFile)
		for _, e := range errs {
			ui.Plain("  - %s", e)
		}
		return fmt.Errorf("%d validation error(s)", len(errs))
	}

	// Show resolved order.
	order, orderErr := provision.ResolveOrder(spec)
	if orderErr != nil {
		ui.Warn("Could not resolve start order: %v", orderErr)
	}

	ui.Success("Valid: %s (%d services, %d networks, %d volumes)",
		specFile, len(spec.Services), len(spec.Networks), len(spec.Volumes))

	if orderErr == nil {
		ui.Info("Start order: %s", joinStrings(order))
	}

	for name, svc := range spec.Services {
		deps := ""
		if len(svc.DependsOn) > 0 {
			deps = fmt.Sprintf(" (depends on: %s)", joinStrings(svc.DependsOn))
		}
		hc := ""
		if svc.HealthCheck != nil {
			hc = " [healthcheck]"
		}
		ui.Plain("  %s: %s%s%s", name, svc.Image, deps, hc)
	}

	return nil
}

// --- up ----------------------------------------------------------------------

func provisionUpCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "up",
		Short: "Bring up the environment defined in a spec file",
		RunE:  runProvisionUp,
	}
	cmd.Flags().StringP("file", "f", ".dkt.yaml", "path to the environment spec file")
	cmd.Flags().BoolP("detach", "d", false, "run in background")
	return cmd
}

func runProvisionUp(cmd *cobra.Command, _ []string) error {
	config.InitOutput()
	specFile, _ := cmd.Flags().GetString("file")
	detach, _ := cmd.Flags().GetBool("detach")

	spec, err := provision.LoadSpec(specFile)
	if err != nil {
		return err
	}

	client, err := config.DockerClient()
	if err != nil {
		return err
	}
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	engine := provision.NewEngine(client, spec)
	return engine.Up(ctx, detach)
}

// --- down --------------------------------------------------------------------

func provisionDownCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "down",
		Short: "Tear down a provisioned environment",
		RunE:  runProvisionDown,
	}
	cmd.Flags().StringP("file", "f", ".dkt.yaml", "path to the environment spec file")
	cmd.Flags().BoolP("volumes", "V", false, "also remove associated volumes")
	return cmd
}

func runProvisionDown(cmd *cobra.Command, _ []string) error {
	config.InitOutput()
	specFile, _ := cmd.Flags().GetString("file")
	removeVolumes, _ := cmd.Flags().GetBool("volumes")

	spec, err := provision.LoadSpec(specFile)
	if err != nil {
		return err
	}

	client, err := config.DockerClient()
	if err != nil {
		return err
	}
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	engine := provision.NewEngine(client, spec)
	return engine.Down(ctx, removeVolumes)
}

// --- status ------------------------------------------------------------------

func provisionStatusCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show the status of a provisioned environment",
		RunE:  runProvisionStatus,
	}
	cmd.Flags().StringP("file", "f", ".dkt.yaml", "path to the environment spec file")
	return cmd
}

func runProvisionStatus(cmd *cobra.Command, _ []string) error {
	config.InitOutput()
	specFile, _ := cmd.Flags().GetString("file")

	spec, err := provision.LoadSpec(specFile)
	if err != nil {
		return err
	}

	client, err := config.DockerClient()
	if err != nil {
		return err
	}
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	engine := provision.NewEngine(client, spec)
	return engine.Status(ctx)
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func joinStrings(ss []string) string {
	result := ""
	for i, s := range ss {
		if i > 0 {
			result += " -> "
		}
		result += s
	}
	return result
}
