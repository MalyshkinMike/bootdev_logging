package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"syscall"
	"time"
	"log/slog"
	"bufio"
	"fmt"
	"boot.dev/linko/internal/store"
)

type closeFunc func() error

func initializeLogger(logFilePath string) (*slog.Logger, closeFunc, error) {
	if logFilePath != "" {
		file, err := os.OpenFile(logFilePath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to open log file: %w", err)
		}
		bufferedFile := bufio.NewWriterSize(file, 8192)
		infoHandler := slog.NewTextHandler(bufferedFile, &slog.HandlerOptions {
			Level: slog.LevelInfo,
		})
		debugHandler := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions {
			Level: slog.LevelDebug,
		})
		return slog.New(slog.NewMultiHandler(
				infoHandler,
				debugHandler,
			)), closeFunc(func() error {
			if err := bufferedFile.Flush(); err != nil {
				return err
			}
			if err = file.Close(); err != nil {
				return err
			}
			return nil
		}), nil
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	})), closeFunc(func() error { return nil }), nil
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	httpPort := flag.Int("port", 8899, "port to listen on")
	dataDir := flag.String("data", "./data", "directory to store data")
	flag.Parse()
	status := run(ctx, cancel, *httpPort, *dataDir)
	cancel()
	os.Exit(status)
}

func run(ctx context.Context, cancel context.CancelFunc, httpPort int, dataDir string) int {
	logger, closeFunction, err := initializeLogger(os.Getenv("LINKO_LOG_FILE"))
	if err != nil {
		slog.Error(fmt.Sprintf("failed to initialize logger: %v", err))
		return 1
	}
	defer func() {
		err := closeFunction()
		if err != nil {
			slog.Error(fmt.Sprintf("Error cleaning up: %v", err))
		}
	}()
	st, err := store.New(dataDir, logger)
	if err != nil {
		logger.Error(fmt.Sprintf("failed to create store: %v", err))
		return 1
	}
	s := newServer(*st, httpPort, cancel, logger)
	s.logger.Debug(fmt.Sprintf("Linko is running on http://localhost:%v", httpPort))
	var serverErr error
	go func() {
		serverErr = s.start()
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s.logger.Debug("Linko is shutting down")

	if err := s.shutdown(shutdownCtx); err != nil {
		s.logger.Error(fmt.Sprintf("failed to shutdown server: %v", err))
		return 1
	}
	if serverErr != nil {
		s.logger.Error(fmt.Sprintf("server error: %v", serverErr))
		return 1
	}
	return 0
}
