package cli

import (
	"errors"

	"github.com/spf13/cobra"
)

// Placeholder: replaced by the real command.
func (a *App) toolsCmd() *cobra.Command {
	return &cobra.Command{Use: "tools", Short: "Package managers, repositories and system tools", Hidden: true, Args: cobra.ArbitraryArgs,
		RunE: func(*cobra.Command, []string) error { return errors.New("not written yet") }}
}
