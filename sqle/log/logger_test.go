package log

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type trackingWriteCloser struct {
	buf    bytes.Buffer
	closed bool
}

func (w *trackingWriteCloser) Write(p []byte) (int, error) {
	return w.buf.Write(p)
}

func (w *trackingWriteCloser) Close() error {
	w.closed = true
	return nil
}

func TestResolveLogOutput(t *testing.T) {
	t.Run("default to file", func(t *testing.T) {
		t.Setenv("SQLE_LOG_OUTPUT", "")
		t.Setenv("DMS_LOG_OUTPUT", "")
		got, err := ResolveLogOutput("")
		if err != nil || got != OutputFile {
			t.Fatalf("got (%q, %v), want (%q, nil)", got, err, OutputFile)
		}
	})

	t.Run("yaml trims whitespace and normalizes case", func(t *testing.T) {
		t.Setenv("SQLE_LOG_OUTPUT", "")
		t.Setenv("DMS_LOG_OUTPUT", "")
		got, err := ResolveLogOutput("  Both ")
		if err != nil || got != OutputBoth {
			t.Fatalf("got (%q, %v), want (%q, nil)", got, err, OutputBoth)
		}
	})

	t.Run("blank yaml falls back to file", func(t *testing.T) {
		t.Setenv("SQLE_LOG_OUTPUT", "")
		t.Setenv("DMS_LOG_OUTPUT", "")
		got, err := ResolveLogOutput("   ")
		if err != nil || got != OutputFile {
			t.Fatalf("got (%q, %v), want (%q, nil)", got, err, OutputFile)
		}
	})

	t.Run("service env overrides global env and yaml", func(t *testing.T) {
		t.Setenv("SQLE_LOG_OUTPUT", "both")
		t.Setenv("DMS_LOG_OUTPUT", "stdout")
		got, err := ResolveLogOutput("file")
		if err != nil || got != OutputBoth {
			t.Fatalf("got (%q, %v), want (%q, nil)", got, err, OutputBoth)
		}
	})

	t.Run("blank service env falls back to global env", func(t *testing.T) {
		t.Setenv("SQLE_LOG_OUTPUT", "  ")
		t.Setenv("DMS_LOG_OUTPUT", "STDOUT")
		got, err := ResolveLogOutput("file")
		if err != nil || got != OutputStdout {
			t.Fatalf("got (%q, %v), want (%q, nil)", got, err, OutputStdout)
		}
	})

	t.Run("blank envs fall back to yaml", func(t *testing.T) {
		t.Setenv("SQLE_LOG_OUTPUT", "   ")
		t.Setenv("DMS_LOG_OUTPUT", "\t ")
		got, err := ResolveLogOutput("stdout")
		if err != nil || got != OutputStdout {
			t.Fatalf("got (%q, %v), want (%q, nil)", got, err, OutputStdout)
		}
	})

	t.Run("invalid yaml value returns error", func(t *testing.T) {
		t.Setenv("SQLE_LOG_OUTPUT", "")
		t.Setenv("DMS_LOG_OUTPUT", "")
		if _, err := ResolveLogOutput("stderr"); err == nil {
			t.Fatalf("expected error for invalid mode")
		}
	})

	t.Run("invalid service env returns error", func(t *testing.T) {
		t.Setenv("SQLE_LOG_OUTPUT", "console")
		t.Setenv("DMS_LOG_OUTPUT", "stdout")
		if _, err := ResolveLogOutput("file"); err == nil {
			t.Fatalf("expected error for invalid service env")
		}
	})

	t.Run("invalid global env returns error", func(t *testing.T) {
		t.Setenv("SQLE_LOG_OUTPUT", "")
		t.Setenv("DMS_LOG_OUTPUT", "console")
		if _, err := ResolveLogOutput("file"); err == nil {
			t.Fatalf("expected error for invalid global env")
		}
	})
}

func TestNewLogOutput(t *testing.T) {
	t.Run("stdout mode does not create dir and close does not close stdout", func(t *testing.T) {
		stdoutStub := &trackingWriteCloser{}
		nonExistentDir := filepath.Join(t.TempDir(), "no-dir")
		wc, err := newLogOutputWithStdout(OutputStdout, nonExistentDir, "/sqled.log", 10, 1, stdoutStub)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if _, err := wc.Write([]byte("sqle stdout\n")); err != nil {
			t.Fatalf("write failed: %v", err)
		}
		if err := wc.Close(); err != nil {
			t.Fatalf("close failed: %v", err)
		}
		if err := wc.Close(); err != nil {
			t.Fatalf("second close failed: %v", err)
		}
		if stdoutStub.closed {
			t.Fatalf("expected stdout writer not to be closed")
		}
		if !strings.Contains(stdoutStub.buf.String(), "sqle stdout") {
			t.Fatalf("missing stdout content: %q", stdoutStub.buf.String())
		}
		if _, err := os.Stat(nonExistentDir); !os.IsNotExist(err) {
			t.Fatalf("expected dir not to exist, stat err=%v", err)
		}
	})

	t.Run("both mode writes to stdout and file and close does not close stdout", func(t *testing.T) {
		stdoutStub := &trackingWriteCloser{}
		dir := t.TempDir()
		wc, err := newLogOutputWithStdout(OutputBoth, dir, "/api.log", 10, 1, stdoutStub)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if _, err := wc.Write([]byte("sqle both\n")); err != nil {
			t.Fatalf("write failed: %v", err)
		}
		if err := wc.Close(); err != nil {
			t.Fatalf("close failed: %v", err)
		}
		if err := wc.Close(); err != nil {
			t.Fatalf("second close failed: %v", err)
		}
		if stdoutStub.closed {
			t.Fatalf("expected stdout writer not to be closed")
		}
		data, err := os.ReadFile(filepath.Join(dir, "api.log"))
		if err != nil {
			t.Fatalf("read file failed: %v", err)
		}
		if !strings.Contains(stdoutStub.buf.String(), "sqle both") || !strings.Contains(string(data), "sqle both") {
			t.Fatalf("expected log in both stdout (%q) and file (%q)", stdoutStub.buf.String(), string(data))
		}
	})

	t.Run("file mode writes only to file", func(t *testing.T) {
		stdoutStub := &trackingWriteCloser{}
		dir := t.TempDir()
		wc, err := newLogOutputWithStdout(OutputFile, dir, "/sqled.log", 10, 1, stdoutStub)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if _, err := wc.Write([]byte("sqle file\n")); err != nil {
			t.Fatalf("write failed: %v", err)
		}
		if err := wc.Close(); err != nil {
			t.Fatalf("close failed: %v", err)
		}
		if err := wc.Close(); err != nil {
			t.Fatalf("second close failed: %v", err)
		}
		if stdoutStub.buf.Len() != 0 {
			t.Fatalf("expected nothing written to stdout, got %q", stdoutStub.buf.String())
		}
		data, err := os.ReadFile(filepath.Join(dir, "sqled.log"))
		if err != nil {
			t.Fatalf("read file failed: %v", err)
		}
		if !strings.Contains(string(data), "sqle file") {
			t.Fatalf("missing file content: %q", string(data))
		}
	})

	t.Run("invalid mode returns error", func(t *testing.T) {
		if _, err := NewLogOutput("invalid", t.TempDir(), "/sqled.log", 10, 1); err == nil {
			t.Fatalf("expected error for invalid mode")
		}
	})
}

func TestInitLoggerWithOutputInvalid(t *testing.T) {
	t.Setenv("SQLE_LOG_OUTPUT", "")
	t.Setenv("DMS_LOG_OUTPUT", "")
	if err := InitLoggerWithOutput(t.TempDir(), 10, 1, "invalid"); err == nil {
		t.Fatalf("expected InitLoggerWithOutput to fail on invalid mode")
	}
}
