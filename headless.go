package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"projecthub/internal/app"
)

func runHeadless() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dataDir := ""
	// An installed headless service must not depend on the task's working
	// directory (Task Scheduler usually starts in System32). Keep the same
	// stable per-user directory as the desktop shell unless DATA_DIR says
	// otherwise; config.Load still lets config.json/env override it.
	if strings.TrimSpace(os.Getenv("DATA_DIR")) == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return fmt.Errorf("resolve user config directory: %w", err)
		}
		dataDir = filepath.Join(base, "ProjectHub")
	}

	runtime, err := app.Start(app.StartOptions{
		DataDirOverride: dataDir,
		Web:             webAssets(),
		Version:         version,
	})
	if err != nil {
		return err
	}
	return runtime.Wait(ctx)
}
