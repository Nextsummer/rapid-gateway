package log

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/sirupsen/logrus"
)

const (
	// DefaultLogDir is the default log directory.
	DefaultLogDir = "./logs"
	// DefaultLogFile is the default log file name.
	DefaultLogFile = "rapid.log"
)

var (
	// Info / Warn / Error expose logrus-backed loggers for compatibility.
	Info  = logrus.StandardLogger().WithField("level", "info")
	Warn  = logrus.StandardLogger().WithField("level", "warn")
	Error = logrus.StandardLogger().WithField("level", "error")
)

// LogConfig provides log directory and file name (e.g. config.RapidConfig).
type LogConfig interface {
	LogDirOrDefault() string
	LogFileOrDefault() string
}

// Init initializes logrus from cfg; uses ./logs and rapid.log when unset.
func Init(cfg LogConfig) {
	if cfg != nil {
		InitLog(cfg.LogDirOrDefault(), cfg.LogFileOrDefault())
		return
	}
	InitLog(DefaultLogDir, DefaultLogFile)
}

// InitLog initializes logrus with the given dir and file; empty strings use defaults.
func InitLog(logDir, logFile string) {
	if logDir == "" {
		logDir = DefaultLogDir
	}
	if logFile == "" {
		logFile = DefaultLogFile
	}
	logDir = strings.TrimSpace(logDir)
	logFile = strings.TrimSpace(logFile)
	if logFile == "" {
		logFile = DefaultLogFile
	}

	logrus.SetFormatter(&logrus.TextFormatter{
		FullTimestamp:   true,
		TimestampFormat: "2006-01-02 15:04:05.000",
		DisableQuote:    true,
	})
	logrus.SetLevel(logrus.InfoLevel)

	if err := os.MkdirAll(logDir, 0755); err != nil {
		logrus.Fatalf("create log dir %s: %v", logDir, err)
	}
	fpath := filepath.Join(logDir, logFile)
	f, err := os.OpenFile(fpath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		logrus.Fatalf("open log file %s: %v", fpath, err)
	}
	logrus.SetOutput(io.MultiWriter(os.Stdout, f))
}

// Logger returns the standard logrus.Logger for structured fields (e.g. trace_id).
func Logger() *logrus.Logger {
	return logrus.StandardLogger()
}

// SetLevel sets the log level (e.g. logrus.DebugLevel, logrus.InfoLevel).
func SetLevel(level logrus.Level) {
	logrus.SetLevel(level)
}
