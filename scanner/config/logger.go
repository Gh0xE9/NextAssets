package config

import (
	"context"
	"fmt"
	gormLogger "gorm.io/gorm/logger"
	"log"
	"os"
	"time"
)

type CustomLogger struct {
	LogLevel      gormLogger.LogLevel
	SlowThreshold time.Duration
	Logger        *log.Logger
}

func NewLogger(level gormLogger.LogLevel, logFile string) gormLogger.Interface {
	var output *os.File
	if logFile != "" {
		var err error
		output, err = os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0666)
		if err != nil {
			panic(fmt.Sprintf("cannot open the log file: %v", err))
		}
	} else {
		output = os.Stdout
	}

	return &CustomLogger{
		LogLevel:      level,
		SlowThreshold: 200 * time.Millisecond,
		Logger:        log.New(output, "", log.LstdFlags),
	}
}

func (l *CustomLogger) LogMode(level gormLogger.LogLevel) gormLogger.Interface {
	newlogger := *l
	newlogger.LogLevel = level
	return &newlogger
}

func (l *CustomLogger) Info(ctx context.Context, msg string, data ...interface{}) {
	if l.LogLevel >= gormLogger.Info {
		l.Logger.Printf("[INFO] "+msg, data...)
	}
}

func (l *CustomLogger) Warn(ctx context.Context, msg string, data ...interface{}) {
	if l.LogLevel >= gormLogger.Warn {
		l.Logger.Printf("[WARN] "+msg, data...)
	}
}

func (l *CustomLogger) Error(ctx context.Context, msg string, data ...interface{}) {
	if l.LogLevel >= gormLogger.Error {
		l.Logger.Printf("[ERROR] "+msg, data...)
	}
}

func (l *CustomLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	if l.LogLevel <= gormLogger.Silent {
		return
	}

	elapsed := time.Since(begin)
	sql, rows := fc()

	switch {
	case err != nil && l.LogLevel >= gormLogger.Error:
		l.Logger.Printf("[ERROR] [%s] %s [rows:%d] %v", elapsed, sql, rows, err)
	case elapsed > l.SlowThreshold && l.LogLevel >= gormLogger.Warn:
		l.Logger.Printf("[SLOW]  [%s] %s [rows:%d]", elapsed, sql, rows)
	case l.LogLevel >= gormLogger.Info:
		l.Logger.Printf("[SQL]   [%s] %s [rows:%d]", elapsed, sql, rows)
	}
}
