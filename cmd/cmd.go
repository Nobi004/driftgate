package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/nobi004/driftgate/internal/config"
)

type RuntimeError struct {
	Code int
	Err  error
}

func (e RuntimeError) Error() string {
	return e.Err.Error()
}

func (e RuntimeError) Unwrap() error {
	return e.Err
}

// Execute is the entry point for the driftgate application
func Execute() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := rootCmd.ExecuteContext(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		if config.IsValidationError(err) {
			os.Exit(2)
		}
		var runtimeErr RuntimeError
		if errors.As(err, &runtimeErr) {
			os.Exit(runtimeErr.Code)
		}
		os.Exit(2)
	}
}
