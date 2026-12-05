// Package logger sets up structured logging (zap behind the logr interface).
//
// Use it everywhere as:
//
//	logger.Log.Info("[pkg] something happened", "key", value)
//	logger.Log.Error(err, "[pkg] something failed", "key", value)
//
// It also lets other packages Subscribe to log entries; the healthz demo uses
// this to stream probe-related log lines to the browser.
package logger

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/go-logr/logr"
	"github.com/go-logr/zapr"
	"github.com/vasu1124/introspect/pkg/config"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"k8s.io/klog/v2"
)

// Log is the main logger
var Log logr.Logger

// LogEntry represents a captured log entry from zap
type LogEntry struct {
	Time    time.Time
	Level   string
	Message string
	Fields  map[string]any
}

// LogSubscriber is a callback function for receiving log entries
type LogSubscriber func(entry LogEntry)

// subscription pairs a cheap message filter with the callback.
// The filter runs first, so we only do the (more expensive) field encoding
// for entries a subscriber actually wants.
type subscription struct {
	match func(message string) bool
	fn    LogSubscriber
}

var (
	subscribersMu sync.RWMutex
	subscribers   = make(map[uint64]subscription)
	nextSubID     uint64
)

// Subscribe registers fn to receive every log entry whose message satisfies
// match. It returns a function that unsubscribes again.
func Subscribe(match func(message string) bool, fn LogSubscriber) (unsubscribe func()) {
	subscribersMu.Lock()
	defer subscribersMu.Unlock()
	nextSubID++
	id := nextSubID
	subscribers[id] = subscription{match: match, fn: fn}
	return func() {
		subscribersMu.Lock()
		delete(subscribers, id)
		subscribersMu.Unlock()
	}
}

// broadcastCore is a zapcore.Core that forwards entries to subscribers.
type broadcastCore struct {
	zapcore.LevelEnabler
	fields []zapcore.Field // fields added with logger.WithValues(...)
}

func (c *broadcastCore) With(fields []zapcore.Field) zapcore.Core {
	all := append(append([]zapcore.Field{}, c.fields...), fields...)
	return &broadcastCore{LevelEnabler: c.LevelEnabler, fields: all}
}

func (c *broadcastCore) Check(entry zapcore.Entry, ce *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if c.Enabled(entry.Level) {
		return ce.AddCore(entry, c)
	}
	return ce
}

func (c *broadcastCore) Write(entry zapcore.Entry, fields []zapcore.Field) error {
	// Collect interested subscribers while holding the lock as briefly as possible.
	subscribersMu.RLock()
	var subs []LogSubscriber
	for _, s := range subscribers {
		if s.match(entry.Message) {
			subs = append(subs, s.fn)
		}
	}
	subscribersMu.RUnlock()

	if len(subs) == 0 {
		return nil
	}

	enc := zapcore.NewMapObjectEncoder()
	for _, f := range c.fields {
		f.AddTo(enc)
	}
	for _, f := range fields {
		f.AddTo(enc)
	}

	le := LogEntry{
		Time:    entry.Time,
		Level:   entry.Level.String(),
		Message: entry.Message,
		Fields:  enc.Fields,
	}
	for _, fn := range subs {
		fn(le)
	}
	return nil
}

func (c *broadcastCore) Sync() error {
	return nil
}

// init gives every package a working logger, even before flags are parsed.
// cmd/introspect calls InitZap again once --log-level/--development are known.
func init() {
	InitZap()
}

// InitZap (re)initializes the logger from config.Default.LogLevel and
// config.Default.Development.
func InitZap() {
	zapConfig := zap.NewProductionConfig()
	if config.Default.Development {
		zapConfig = zap.NewDevelopmentConfig()
	}

	level, err := zapcore.ParseLevel(config.Default.LogLevel)
	if err != nil {
		fmt.Fprintf(os.Stderr, "log-level %q not recognized, using info\n", config.Default.LogLevel)
		level = zapcore.InfoLevel
	}
	zapConfig.Level = zap.NewAtomicLevelAt(level)

	bCore := &broadcastCore{LevelEnabler: zapConfig.Level}
	log, err := zapConfig.Build(zap.WrapCore(func(c zapcore.Core) zapcore.Core {
		return zapcore.NewTee(c, bCore)
	}))
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot build logger: %v\n", err)
		os.Exit(1)
	}
	Log = zapr.NewLogger(log)

	klog.SetLogger(Log)
}
