package main

import (
	"context"
	"errors"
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
		if errors.Is(err, app.ErrListen) {
			return fmt.Errorf("%w\n端口无法使用：请在数据目录的 config.json 里修改 \"port\"（例如 {\"port\": 8090}），或设置环境变量 PORT 后重新启动", err)
		}
		return err
	}
	return runtime.Wait(ctx)
}
