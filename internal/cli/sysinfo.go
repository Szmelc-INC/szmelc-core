package cli

import (
	"errors"

	"github.com/spf13/cobra"
)

// Placeholder: replaced by the real command.
func (a *App) fetchCmd() *cobra.Command {
	return &cobra.Command{Use: "fetch", Short: "System dashboard: OS, hardware, firmware, software", Hidden: true, Args: cobra.ArbitraryArgs,
		RunE: func(*cobra.Command, []string) error { return errors.New("not written yet") }}
}
