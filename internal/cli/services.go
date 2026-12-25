package cli

import (
	"errors"

	"github.com/spf13/cobra"
)

// Placeholder: replaced by the real command.
func (a *App) daemonsCmd() *cobra.Command {
	return &cobra.Command{Use: "daemons", Short: "Szmelc daemons and services", Hidden: true, Args: cobra.ArbitraryArgs,
		RunE: func(*cobra.Command, []string) error { return errors.New("not written yet") }}
}

// Placeholder: replaced by the real command.
func (a *App) psCmd() *cobra.Command {
	return &cobra.Command{Use: "ps", Short: "Szmelc processes, like a task manager", Hidden: true, Args: cobra.ArbitraryArgs,
		RunE: func(*cobra.Command, []string) error { return errors.New("not written yet") }}
}
