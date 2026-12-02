package main

import (
	"os"
	"log/slog"
	"bufio"
	"fmt"
	pkgerr "github.com/pkg/errors"
	"errors"
	"boot.dev/linko/internal/linkoerr"
	"boot.dev/linko/internal/build"
	"github.com/lmittmann/tint"
	"github.com/mattn/go-isatty"
)

type closeFunc func() error

type multiError interface {
	error
	Unwrap() []error
}

type stackTracer interface {
	error
	StackTrace() pkgerr.StackTrace
}

func errorAttrs(err error) []slog.Attr {
	attrs := []slog.Attr {
		{
			Key: "message",
			Value: slog.StringValue(err.Error()),
		},
	}
	attrs = append(attrs, linkoerr.Attrs(err)...)
	if stackErr, ok := errors.AsType[stackTracer](err); ok {
		attrs = append(attrs, slog.Attr {
			Key: "stack_trace",
			Value: slog.StringValue(fmt.Sprintf("%+v", stackErr.StackTrace())),
		})
	}
	return attrs
}

func replaceAttr(groups []string, a slog.Attr) slog.Attr {
	if a.Key == "error" {
		err, ok := a.Value.Any().(error)
		if !ok {
			return a
		}
		if me, ok := errors.AsType[multiError](err); ok {
			var errAttrs []slog.Attr
			for i, err := range me.Unwrap() {
				errAttrs = append(errAttrs, slog.GroupAttrs(fmt.Sprintf("error_%d", i+1), errorAttrs(err)...))
			}
			return slog.GroupAttrs("errors", errAttrs...)
		}
		return slog.GroupAttrs("error", errorAttrs(err)...)
	}
	return a
}

func initializeLogger(logFilePath string) (*slog.Logger, closeFunc, error) {
	env := os.Getenv("ENV")
	hostname, _ := os.Hostname()
	handlers := []slog.Handler{
		tint.NewTextHandler(os.Stderr, &tint.Options{
			Level:				slog.LevelDebug,
			ReplaceAttr:	replaceAttr,
			NoColor:			!(isatty.IsTerminal(os.Stderr.Fd()) || isatty.IsCygwinTerminal(os.Stderr.Fd())),
		}),
	}
	closers := []closeFunc{}

	if logFilePath != "" {
		file, err := os.OpenFile(logFilePath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to open log file: %w", err)
		}
		bufferedFile := bufio.NewWriterSize(file, 8192)
		handlers.append(handlers, slog.NewJSONHandler(bufferedFile, &slog.HandlerOptions {
			Level: slog.LevelInfo,
			ReplaceAttr: replaceAttr,
		}))
		closeFunc := func() error {
			if err := bufferedFile.Flush(); err != nil {
				return fmt.Errorf("failed to flush log file: %w", err)
			}
			if err := file.Close(); err != nil {
				return fmt.Errorf("failed to close log file: %w", err)
			}
			return nil
		}
		closers = append(closers, closeFunc)
		return logger, closeFunc(func() error {
			if err := bufferedFile.Flush(); err != nil {
				return err
			}
			if err = file.Close(); err != nil {
				return err
			}
			return nil
		}), nil
	}
	closer := func() error {
		var errs []error
		for _, closerFunc := range closers {
			if err := close(); err != nil {
				errs = append(errs, err)
			}
		}
		return errors.Join(errs...)
	}
	logger := slog.New(slog.NewMultiHandler(handlers...))
	logger = logger.With(
		slog.String("git_sha", build.GitSHA),
		slog.String("build_time", build.BuildTime),
		slog.String("env", env),
		slog.String("hostname", hostname),
	)
	return logger, closer, nil
}
