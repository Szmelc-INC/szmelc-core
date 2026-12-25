// Command szmelc is Szmelc Core, the base of all Szmelc software.
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/Szmelc-INC/szmelc-core/internal/apps"
	"github.com/Szmelc-INC/szmelc-core/internal/cli"
	"github.com/Szmelc-INC/szmelc-core/internal/tui"
)

func main() {
	// Windows launchers of installed apps are copies of this program.
	if code, ok := apps.RunShim(); ok {
		os.Exit(code)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(cli.Main(ctx, tui.Run))
}
