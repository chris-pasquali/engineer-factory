package main

import (
	"os"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/chris-pasquali/engineer-factory/internal/setup"
)

func setupCmd() *cobra.Command {
	var envPath, examplePath string
	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Prompt for secrets and write .env without printing them",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := setup.Config{
				In:          cmd.InOrStdin(),
				Out:         cmd.OutOrStdout(),
				EnvPath:     envPath,
				ExamplePath: examplePath,
				Check:       setup.CheckGitHubToken,
			}
			if f, ok := cmd.InOrStdin().(*os.File); ok && term.IsTerminal(int(f.Fd())) {
				fd := int(f.Fd())
				cfg.ReadPassword = func() (string, error) {
					raw, err := term.ReadPassword(fd)
					return string(raw), err
				}
			}
			return setup.Run(cfg)
		},
	}
	cmd.Flags().StringVar(&envPath, "env", ".env", "env file to write")
	cmd.Flags().StringVar(&examplePath, "example", ".env.example", "env template")
	return cmd
}
