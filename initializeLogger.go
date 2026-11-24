package main

import (
	"os"
	"log/slog"
	"bufio"
	"fmt"
	pkgerr "github.com/pkg/errors"
	"errors"
)

type closeFunc func() error

type stackTracer interface {
	error
	StackTrace() pkgerr.StackTrace
}

func replaceAttr(groups []string, a slog.Attr) slog.Attr {
	if a.Key == "error" {
		err, ok := a.Value.Any().(error)
		if !ok {
			return a
		}
		if stackErr, ok := errors.AsType[stackTracer](err); ok {
			return slog.GroupAttrs("error", slog.Attr{
				Key: "message",
				Value: slog.StringValue(stackErr.Error()),
			}, slog.Attr {
				Key: "stack_trace",
				Value: slog.StringValue(fmt.Sprintf("%+v", stackErr.StackTrace())),
			})
		}
	}
	return a
}

func initializeLogger(logFilePath string) (*slog.Logger, closeFunc, error) {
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
		ReplaceAttr: replaceAttr,
	})), closeFunc(func() error { return nil }), nil
}
