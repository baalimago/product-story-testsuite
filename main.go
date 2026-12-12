// Command psts runs Kennel Bench, the product story test suite: it runs the hidden tests
// against an implementation of the Kennel API and checks the spec series.
//
// Stdout carries results; errors go to stderr.
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/baalimago/product-story-testsuite/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	// The first interrupt ends ctx; a second one ends the process at once.
	context.AfterFunc(ctx, stop)
	os.Exit(cli.Run(ctx, os.Args))
}
