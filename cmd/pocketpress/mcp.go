package main

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/pocketpress/pocketpress/internal/app"
	"github.com/pocketpress/pocketpress/internal/mcp"
)

func newMCPCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "mcp",
		Short: "Serve PocketPress agent tools on stdio",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return mcp.Serve(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout(),
				os.Getenv("PP_AGENT_URL"), os.Getenv("PP_AGENT_TOKEN"), app.Version)
		},
	}
}
