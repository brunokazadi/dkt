package dkt

import (
	"fmt"
	"runtime"
	"runtime/debug"

	"github.com/spf13/cobra"

	"github.com/brunokazadi/dkt/internal/config"
	"github.com/brunokazadi/dkt/internal/ui"
)

func init() {
	rootCmd.AddCommand(versionCmd())
}

func versionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print version and build information",
		RunE:  runVersion,
	}

	cmd.Flags().Bool("short", false, "print only the version string")
	return cmd
}

func runVersion(cmd *cobra.Command, _ []string) error {
	config.InitOutput()
	short, _ := cmd.Flags().GetBool("short")

	ver := rootCmd.Version
	if ver == "" {
		ver = "dev"
	}

	if short {
		fmt.Println(ver)
		return nil
	}

	info := map[string]string{
		"version":    ver,
		"go":         runtime.Version(),
		"os":         runtime.GOOS,
		"arch":       runtime.GOARCH,
		"compiler":   runtime.Compiler,
	}

	// Extract VCS info from build metadata.
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				if len(s.Value) > 12 {
					info["commit"] = s.Value[:12]
				} else {
					info["commit"] = s.Value
				}
			case "vcs.time":
				info["built"] = s.Value
			case "vcs.modified":
				if s.Value == "true" {
					info["dirty"] = "true"
				}
			}
		}
	}

	if ui.IsJSON() {
		return ui.JSON(info)
	}

	ui.Bold("dkt %s", ver)
	ui.Blank()
	ui.KV("Go", info["go"])
	ui.KV("OS/Arch", info["os"]+"/"+info["arch"])
	ui.KV("Compiler", info["compiler"])
	if v, ok := info["commit"]; ok {
		dirty := ""
		if info["dirty"] == "true" {
			dirty = " (dirty)"
		}
		ui.KV("Commit", v+dirty)
	}
	if v, ok := info["built"]; ok {
		ui.KV("Built", v)
	}

	return nil
}
