package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"syscall"
	"time"
	"log/slog"
	"fmt"
	"boot.dev/linko/internal/store"
)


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
