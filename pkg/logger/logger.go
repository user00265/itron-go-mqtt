package logger

import (
	"os"
	"strings"

	"github.com/sirupsen/logrus"
)

var log *logrus.Logger

func init() {
	log = logrus.New()

	// Set default format
	log.SetFormatter(&logrus.TextFormatter{
		FullTimestamp: true,
		ForceColors:   true,
	})

	// Parse log level from environment variable
	logLevel := strings.ToUpper(os.Getenv("LOGLEVEL"))
	if logLevel == "" {
		logLevel = "INFO" // Default to INFO instead of DEBUG for production
	}

	// Map environment log levels to logrus levels
	var level logrus.Level
	switch logLevel {
	case "DEBUG":
		level = logrus.DebugLevel
	case "INFO":
		level = logrus.InfoLevel
	case "NOTICE": // Map NOTICE to INFO as logrus doesn't have NOTICE
		level = logrus.InfoLevel
	case "WARN", "WARNING":
		level = logrus.WarnLevel
	case "ERROR":
		level = logrus.ErrorLevel
	case "CRIT", "CRITICAL":
		level = logrus.FatalLevel
	case "EMER", "EMERGENCY":
		level = logrus.PanicLevel
	default:
		level = logrus.InfoLevel
		log.Warnf("Unknown log level '%s', defaulting to INFO", logLevel)
	}

	log.SetLevel(level)
	log.Infof("Log level set to: %s", level.String())
}

// Get returns the configured logger instance
func Get() *logrus.Logger {
	return log
}

// Convenience functions that match the current usage patterns
func Printf(format string, args ...interface{}) {
	log.Infof(format, args...)
}

func Println(args ...interface{}) {
	log.Info(args...)
}

func Fatalf(format string, args ...interface{}) {
	log.Fatalf(format, args...)
}

// Level-specific convenience functions
func Debug(args ...interface{}) {
	log.Debug(args...)
}

func Debugf(format string, args ...interface{}) {
	log.Debugf(format, args...)
}

func Info(args ...interface{}) {
	log.Info(args...)
}

func Infof(format string, args ...interface{}) {
	log.Infof(format, args...)
}

func Warn(args ...interface{}) {
	log.Warn(args...)
}

func Warnf(format string, args ...interface{}) {
	log.Warnf(format, args...)
}

func Error(args ...interface{}) {
	log.Error(args...)
}

func Errorf(format string, args ...interface{}) {
	log.Errorf(format, args...)
}

func Fatal(args ...interface{}) {
	log.Fatal(args...)
}
