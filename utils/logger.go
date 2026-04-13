package utils

import (
	"context"
	"fmt"
	"loan-disbursal-service/constants"
	"os"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

var baseLogger *zap.SugaredLogger

func InitLogger() {
	encoderConfig := zapcore.EncoderConfig{
		TimeKey:       "ts",
		LevelKey:      "level",
		MessageKey:    "msg",
		CallerKey:     "caller",
		StacktraceKey: "stacktrace",
		EncodeLevel:   zapcore.LowercaseLevelEncoder,
		EncodeTime:    zapcore.ISO8601TimeEncoder,
		EncodeCaller:  zapcore.ShortCallerEncoder,
	}

	core := zapcore.NewCore(
		zapcore.NewJSONEncoder(encoderConfig),
		zapcore.AddSync(os.Stdout),
		zapcore.DebugLevel,
	)

	logger := zap.New(core, zap.AddCaller(), zap.AddCallerSkip(1))
	baseLogger = logger.Sugar()
}

type PrefixedLogger struct {
	prefix string
	logger *zap.SugaredLogger
}

func NewPrefixedLogger(requestID, customerID, routeName string) *PrefixedLogger {
	prefix := fmt.Sprintf("[request_id=%s customer_id=%s route=%s]", requestID, customerID, routeName)
	return &PrefixedLogger{
		prefix: prefix,
		logger: baseLogger,
	}
}

func (l *PrefixedLogger) Info(msg string, keysAndValues ...interface{}) {
	l.logger.Infow(l.prefix+" "+msg, keysAndValues...)
}

func (l *PrefixedLogger) Error(msg string, keysAndValues ...interface{}) {
	l.logger.Errorw(l.prefix+" "+msg, keysAndValues...)
}

func (l *PrefixedLogger) Warn(msg string, keysAndValues ...interface{}) {
	l.logger.Warnw(l.prefix+" "+msg, keysAndValues...)
}

func (l *PrefixedLogger) Debug(msg string, keysAndValues ...interface{}) {
	l.logger.Debugw(l.prefix+" "+msg, keysAndValues...)
}

func (l *PrefixedLogger) WithField(key string, value interface{}) *PrefixedLogger {
	return &PrefixedLogger{
		prefix: l.prefix,
		logger: l.logger.With(key, value),
	}
}

func GetLoggerFromContext(ctx context.Context) *PrefixedLogger {
	if logger, ok := ctx.Value(constants.CtxKeyLogger).(*PrefixedLogger); ok {
		return logger
	}
	return NewPrefixedLogger("unknown", "unknown", "unknown")
}

func LogStartup(msg string) {
	if baseLogger == nil {
		fmt.Printf("[%s] STARTUP: %s\n", time.Now().Format(time.RFC3339), msg)
		return
	}
	baseLogger.Infow("STARTUP: " + msg)
}
