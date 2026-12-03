// Command hetzner-traffic-warnings reproduces Hetzner Robot's Traffic Limit
// Reporting outside Robot. See the README for usage.
package main

import (
	"context"
	"os"
	"os/signal"
	"time"

	"hetzner-traffic-warnings/internal/app"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := app.Run(ctx, os.Args[1:], app.Deps{
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Getenv: os.Getenv,
		Now:    time.Now,
	})
	stop()
	os.Exit(code)
}
