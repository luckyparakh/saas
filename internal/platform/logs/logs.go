// Package logs is central place for all logging
package logs

import (
	"io"
	"log/slog"
	"path"
)

// New create new logger
// Passing io.Writer not stdout so that buffer can be passed and test can check it.
func New(w io.Writer, service string, level slog.Level) *slog.Logger {
	h := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level, ReplaceAttr: utc, AddSource: true})
	return slog.New(h).With("service", service)
}

// Convert attr with slog.TimeKey with UTC value, so all logs are displayed in UTC, irrespective of local time.
func utc(groups []string, a slog.Attr) slog.Attr {
	// len(groups)==0 bcoz timeKey is not part of any logger group
	if a.Key == slog.TimeKey && len(groups) == 0 {
		// Convert the time to UTC before formatting
		t := a.Value.Time().UTC()
		// add Z in format at end as indication of UTC timezone
		// Also not using slog.TimeValue, as it writes as many as digits need remove trailing zeroes
		// TimeValue(t1.UTC())            "time":"2026-12-14T11:13:05.1Z"
		// TimeValue(t2.UTC())            "time":"2026-12-14T11:13:05.12Z"
		// StringValue(t1 fixed format)   "time":"2026-12-14T11:13:05.100Z"
		// StringValue(t2 fixed format)   "time":"2026-12-14T11:13:05.120Z"
		a.Value = slog.StringValue(t.Format("2006-01-02T15:04:05.000Z"))
	}

	// Added extra but not needed in Prod, as lookup will take extra time and resources
	if a.Key == slog.SourceKey {
		v, ok := a.Value.Any().(*slog.Source)
		if !ok {
			return a
		}
		v.File = path.Base(v.File)
		v.Function = path.Base(v.Function)
	}
	return a
}
