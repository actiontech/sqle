package log

import (
	"context"
	"fmt"
	"github.com/sirupsen/logrus"
	rotate "gopkg.in/natefinch/lumberjack.v2"
	gormLog "gorm.io/gorm/logger"
	"io"
	"math/rand"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	OutputFile   = "file"
	OutputStdout = "stdout"
	OutputBoth   = "both"

	envServiceLogOutput = "SQLE_LOG_OUTPUT"
	envGlobalLogOutput  = "DMS_LOG_OUTPUT"
)

type safeWriteCloser struct {
	writer io.Writer
	closer io.Closer
	once   sync.Once
	err    error
}

func (s *safeWriteCloser) Write(p []byte) (int, error) {
	return s.writer.Write(p)
}

func (s *safeWriteCloser) Close() error {
	if s.closer == nil {
		return nil
	}
	s.once.Do(func() {
		s.err = s.closer.Close()
	})
	return s.err
}

func ResolveLogOutput(cfgOutput string) (string, error) {
	raw := strings.TrimSpace(os.Getenv(envServiceLogOutput))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv(envGlobalLogOutput))
	}
	if raw == "" {
		raw = strings.TrimSpace(cfgOutput)
	}
	if raw == "" {
		return OutputFile, nil
	}
	mode := strings.ToLower(raw)
	switch mode {
	case OutputFile, OutputStdout, OutputBoth:
		return mode, nil
	default:
		return "", fmt.Errorf("invalid log output mode %q, must be one of: %s, %s, %s", raw, OutputFile, OutputStdout, OutputBoth)
	}
}

func NewLogOutput(mode, filePath, fileName string, maxSize, maxBackupNum int) (io.WriteCloser, error) {
	return newLogOutputWithStdout(mode, filePath, fileName, maxSize, maxBackupNum, os.Stdout)
}

func newLogOutputWithStdout(mode, filePath, fileName string, maxSize, maxBackupNum int, stdout io.Writer) (io.WriteCloser, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", OutputFile:
		rf := NewRotateFile(filePath, fileName, maxSize, maxBackupNum)
		return &safeWriteCloser{writer: rf, closer: rf}, nil
	case OutputStdout:
		return &safeWriteCloser{writer: stdout}, nil
	case OutputBoth:
		rf := NewRotateFile(filePath, fileName, maxSize, maxBackupNum)
		return &safeWriteCloser{writer: io.MultiWriter(stdout, rf), closer: rf}, nil
	default:
		return nil, fmt.Errorf("invalid log output mode %q, must be one of: %s, %s, %s", mode, OutputFile, OutputStdout, OutputBoth)
	}
}

var std *logrus.Logger

func Logger() *logrus.Logger {
	return std
}

func NewEntry() *logrus.Entry {
	return std.WithFields(logrus.Fields{
		"thread_id": genRandomThreadId(),
	})
}

func init() {
	std = logrus.New()
}

func InitLogger(filePath string, maxSize, maxBackupNum int, debugLog bool) {
	if debugLog {
		std.SetLevel(logrus.DebugLevel)
	}
	std.SetOutput(NewRotateFile(filePath, "/sqled.log", maxSize /*MB*/, maxBackupNum))
}

func InitLoggerWithOutput(filePath string, maxSize, maxBackupNum int, cfgOutput string) error {
	mode, err := ResolveLogOutput(cfgOutput)
	if err != nil {
		return err
	}
	output, err := NewLogOutput(mode, filePath, "/sqled.log", maxSize /*MB*/, maxBackupNum)
	if err != nil {
		return err
	}
	std.SetOutput(output)
	return nil
}

func ExitLogger() {
	w := std.Out
	std.SetOutput(os.Stderr)
	if wc, ok := w.(io.Closer); ok {
		wc.Close()
	}
}

func NewRotateFile(filePath, fileName string, maxSize, maxBackupNum int) *rotate.Logger {
	return &rotate.Logger{
		Filename:   strings.TrimRight(filePath, "/") + fileName,
		MaxSize:    maxSize,
		MaxBackups: maxBackupNum,
	}
}

func genRandomThreadId() string {
	seq := "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	l := len(seq)
	a := rand.Intn(l * l * l)
	return fmt.Sprintf("%c%c%c", seq[a%l], seq[(a/l)%l], seq[(a/l/l)%l])
}

type gormLogWrapper struct {
	logger   *logrus.Entry
	logLevel gormLog.LogLevel
}

func NewGormLogWrapper(level gormLog.LogLevel) *gormLogWrapper {
	h := &gormLogWrapper{
		logger:   Logger().WithField("type", "sql"),
		logLevel: level,
	}
	return h
}

func (h *gormLogWrapper) LogMode(level gormLog.LogLevel) gormLog.Interface {
	h.logLevel = level
	return h
}

func (h *gormLogWrapper) Trace(ctx context.Context, begin time.Time, fc func() (sql string, rowsAffected int64), err error) {
	if h.logLevel != gormLog.Info {
		return
	}
	sql, rowsAffected := fc()
	h.logger.Debugf("trace: sql: %v; rowsAffected: %v; err: %v", sql, rowsAffected, err)
}

func (h *gormLogWrapper) Error(ctx context.Context, format string, a ...interface{}) {
	if h.logLevel >= gormLog.Error {
		h.logger.Error(fmt.Sprintf(format, a...))
	}
}

func (h *gormLogWrapper) Warn(ctx context.Context, format string, a ...interface{}) {
	if h.logLevel >= gormLog.Warn {
		h.logger.Warn(fmt.Sprintf(format, a...))
	}
}

func (h *gormLogWrapper) Info(ctx context.Context, format string, a ...interface{}) {
	if h.logLevel >= gormLog.Info {
		h.logger.Info(fmt.Sprintf(format, a...))
	}
}
