package logger

import (
	"fmt"
	"io"
	"os"
)

type Logger interface {
	Success(msg string, args ...any)
	Info(msg string, args ...any)
	Error(msg string, args ...any)
	Debug(msg string, args ...any)
}

type ConsoleLogger struct {
	IsVerbose bool
	Out       io.Writer
	Err       io.Writer
}

func (l *ConsoleLogger) stdout() io.Writer {
	if l.Out != nil {
		return l.Out
	}
	return os.Stdout
}

func (l *ConsoleLogger) stderr() io.Writer {
	if l.Err != nil {
		return l.Err
	}
	return os.Stderr
}

func (l *ConsoleLogger) Success(msg string, args ...any) {
	_, _ = fmt.Fprintf(l.stdout(), "\033[32m[OK]\033[0m "+msg+"\n", args...)
}

func (l *ConsoleLogger) Info(msg string, args ...any) {
	_, _ = fmt.Fprintf(l.stdout(), "\033[34m[INFO]\033[0m "+msg+"\n", args...)
}

func (l *ConsoleLogger) Error(msg string, args ...any) {
	_, _ = fmt.Fprintf(l.stderr(), "\033[31m[ERROR]\033[0m "+msg+"\n", args...)
}

func (l *ConsoleLogger) Debug(msg string, args ...any) {
	if l.IsVerbose {
		_, _ = fmt.Fprintf(l.stdout(), "\033[90m[DEBUG]\033[0m "+msg+"\n", args...)
	}
}
