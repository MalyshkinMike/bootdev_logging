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
	if logFilePath != "" {
		file, err := os.OpenFile(logFilePath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to open log file: %w", err)
		}
		bufferedFile := bufio.NewWriterSize(file, 8192)
		infoHandler := slog.NewJSONHandler(bufferedFile, &slog.HandlerOptions {
			Level: slog.LevelInfo,
			ReplaceAttr: replaceAttr,
		})
		debugHandler := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions {
			Level: slog.LevelDebug,
			ReplaceAttr: replaceAttr,
		})
		logger := slog.New(slog.NewMultiHandler(
				infoHandler,
				debugHandler,
			))
		logger = logger.With(
			slog.String("git_sha", build.GitSHA),
			slog.String("build_time", build.BuildTime),
			slog.String("env", env),
			slog.String("hostname", hostname),
		)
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
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelDebug,
		ReplaceAttr: replaceAttr,
	}))
	logger = logger.With(
		slog.String("git_sha", build.GitSHA),
		slog.String("build_time", build.BuildTime),
		slog.String("env", env),
		slog.String("hostname", hostname),
	)
	return logger, closeFunc(func() error { return nil }), nil
}
