// Command szmelc is Szmelc Core, the base of all Szmelc software.
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/Szmelc-INC/szmelc-core/internal/cli"
	"github.com/Szmelc-INC/szmelc-core/internal/tui"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(cli.Main(ctx, tui.Run))
}
