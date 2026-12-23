package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"projecthub/internal/backup"
	"projecthub/internal/config"
	"projecthub/internal/httpx"
	"projecthub/internal/jobs"
	"projecthub/internal/realtime"
	"projecthub/internal/store"
)

// ErrListen marks a startup failure caused by the HTTP listener, most often a
// port that is already in use. Desktop mode uses it to offer a port change.
var ErrListen = errors.New("listen")

// StartOptions configures the shared HTTP service startup.
type StartOptions struct {
	DataDirOverride string
	Web             fs.FS
	Version         string
}

// Runtime is the started HTTP service, shared by headless and desktop modes.
type Runtime struct {
	Config          config.Config
	Logger          *slog.Logger
	DB              *sql.DB
	Server          *http.Server
	DataUnavailable bool

	listener   net.Listener
	logCloser  io.Closer
	serverErr  chan error
	hub        *realtime.Hub
	hubCancel  context.CancelFunc
	jobsCancel context.CancelFunc
	jobsDone   chan struct{}

	shutdownOnce sync.Once
	shutdownErr  error
}

// Start loads configuration, logs, the database, migrations and the HTTP
// listener. It returns a runtime even when the database is unavailable, but
// returns an error when configuration, migration or listening fails.
func Start(opts StartOptions) (*Runtime, error) {
	cfg, err := config.Load(os.Getenv, opts.DataDirOverride)
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}

	logger, logCloser, err := httpx.NewLogger(filepath.Join(cfg.DataDir, "logs"), cfg.LogLevel)
	if err != nil {
		return nil, fmt.Errorf("open log: %w", err)
	}
	closeOnError := func(db *sql.DB) {
		if db != nil {
			_ = db.Close()
		}
		_ = logCloser.Close()
	}

	dataUnavailable := false
	db, err := store.Open(filepath.Join(cfg.DataDir, "app.sqlite"))
	if err != nil {
		logger.Error("open database", "error", err)
		dataUnavailable = true
	} else {
		if err := store.QuickCheck(context.Background(), db); err != nil {
			logger.Error("database quick_check failed", "error", err)
			dataUnavailable = true
		} else {
			applied, err := store.Migrate(context.Background(), db, func(pending []string) error {
				backupPath := filepath.Join(cfg.DataDir, "backups",
					"pre-migrate-"+time.Now().Format("20060102-150405")+".sqlite")
				if err := store.BackupTo(context.Background(), db, backupPath); err != nil {
					return fmt.Errorf("backup before migration: %w", err)
				}
				logger.Info("pre-migration backup written", "path", backupPath, "pending", pending)
				return nil
			})
			if err != nil {
				closeOnError(db)
				return nil, fmt.Errorf("migrate database: %w", err)
			}
			if len(applied) > 0 {
				logger.Info("migrations applied", "files", applied)
			}
		}
	}
	if dataUnavailable {
		logger.Error("starting in data-unavailable mode; API requests will return 503")
	}

	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		closeOnError(db)
		return nil, fmt.Errorf("%w %s: %w", ErrListen, addr, err)
	}

	version := opts.Version
	if version == "" {
		version = "dev"
	}
	var hub *realtime.Hub
	var hubCancel context.CancelFunc
	var jobsCancel context.CancelFunc
	var jobsDone chan struct{}
	var backupService *backup.Service
	if db != nil && !dataUnavailable {
		hub = realtime.New(db, time.Now, logger)
		hubCtx, cancel := context.WithCancel(context.Background())
		hubCancel = cancel
		go hub.Run(hubCtx)

		backupService = backup.New(db, cfg.DataDir, time.Now, logger)
		scheduler := jobs.New(db, backupService, time.Now, logger)
		jobsCtx, cancelJobs := context.WithCancel(context.Background())
		jobsCancel = cancelJobs
		jobsDone = make(chan struct{})
		go func() {
			defer close(jobsDone)
			scheduler.Run(jobsCtx)
		}()
	}
	server := &http.Server{
		Addr: addr,
		Handler: New(Deps{
			Config:          cfg,
			DB:              db,
			Log:             logger,
			Version:         version,
			DataUnavailable: dataUnavailable,
			Web:             opts.Web,
			Realtime:        hub,
			Backups:         backupService,
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	runtime := &Runtime{
		Config:          cfg,
		Logger:          logger,
		DB:              db,
		Server:          server,
		DataUnavailable: dataUnavailable,
		listener:        listener,
		logCloser:       logCloser,
		serverErr:       make(chan error, 1),
		hub:             hub,
		hubCancel:       hubCancel,
		jobsCancel:      jobsCancel,
		jobsDone:        jobsDone,
	}
	go func() {
		runtime.serverErr <- server.Serve(listener)
	}()
	logger.Info("http server listening", "addr", addr, "version", version)
	return runtime, nil
}

// URL is the local address the desktop window loads.
func (r *Runtime) URL() string {
	return "http://127.0.0.1:" + strconv.Itoa(r.Config.Port) + "/"
}

// Wait blocks until ctx is canceled or the HTTP server stops.
func (r *Runtime) Wait(ctx context.Context) error {
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return r.Shutdown(shutdownCtx)
	case err := <-r.serverErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		_ = r.Shutdown(context.Background())
		return fmt.Errorf("http server: %w", err)
	}
}

// Shutdown stops the HTTP server and closes the database and logger once.
func (r *Runtime) Shutdown(ctx context.Context) error {
	r.shutdownOnce.Do(func() {
		if r.hub != nil {
			r.hub.Close()
		}
		if r.hubCancel != nil {
			r.hubCancel()
		}
		if r.jobsCancel != nil {
			r.jobsCancel()
		}
		if r.jobsDone != nil {
			select {
			case <-r.jobsDone:
			case <-ctx.Done():
			}
		}
		if r.Server != nil {
			if err := r.Server.Shutdown(ctx); err != nil {
				r.shutdownErr = fmt.Errorf("shutdown http server: %w", err)
			}
		}
		if r.DB != nil {
			if err := r.DB.Close(); err != nil && r.shutdownErr == nil {
				r.shutdownErr = fmt.Errorf("close database: %w", err)
			}
		}
		if r.logCloser != nil {
			if err := r.logCloser.Close(); err != nil && r.shutdownErr == nil {
				r.shutdownErr = fmt.Errorf("close log: %w", err)
			}
		}
	})
	return r.shutdownErr
}
