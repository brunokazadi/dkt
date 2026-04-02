// Package dkt implements the CLI command tree for the DevOps Toolkit.
package dkt

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var cfgFile string

// rootCmd is the top-level command. Every subcommand attaches here.
var rootCmd = &cobra.Command{
	Use:   "dkt",
	Short: "DevOps Toolkit — automate Docker workflows from your terminal",
	Long: `dkt is a CLI tool that wraps the Docker API to automate container
management, log parsing, and environment provisioning.

It replaces scattered shell scripts with a single, tested, documented
binary that standardizes your team's development workflows.`,
	SilenceUsage:  true,
	SilenceErrors: true,
}

// Execute is called by main. It sets the version and runs the root command.
func Execute(version string) error {
	rootCmd.Version = version
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return err
	}
	return nil
}

func init() {
	cobra.OnInitialize(initConfig)

	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "",
		"config file (default is $HOME/.dkt.yaml)")
	rootCmd.PersistentFlags().String("docker-host", "",
		"override DOCKER_HOST (e.g. unix:///var/run/docker.sock)")
	rootCmd.PersistentFlags().BoolP("verbose", "v", false,
		"enable verbose/debug output")
	rootCmd.PersistentFlags().StringP("output", "o", "text",
		"output format: text | json | table")

	// Bind flags to viper so env vars and config file also work.
	_ = viper.BindPFlag("docker_host", rootCmd.PersistentFlags().Lookup("docker-host"))
	_ = viper.BindPFlag("verbose", rootCmd.PersistentFlags().Lookup("verbose"))
	_ = viper.BindPFlag("output", rootCmd.PersistentFlags().Lookup("output"))

	// Register subcommand groups.
	rootCmd.AddCommand(containerCmd())
	rootCmd.AddCommand(logsCmd())
	rootCmd.AddCommand(provisionCmd())
	rootCmd.AddCommand(envCmd())
}

func initConfig() {
	if cfgFile != "" {
		viper.SetConfigFile(cfgFile)
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return
		}
		viper.AddConfigPath(home)
		viper.SetConfigName(".dkt")
		viper.SetConfigType("yaml")
	}

	viper.SetEnvPrefix("DKT")
	viper.AutomaticEnv()

	// Silently ignore missing config — that's fine for first run.
	_ = viper.ReadInConfig()
}
