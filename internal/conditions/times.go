package conditions

import (
	"database/sql"
	"fmt"
	"time"
)

// A time as the store keeps it, read straight into its place by Scan. The
// store keeps times two ways: as stamp writes them, RFC 3339 text, and as
// milliseconds since 1970. Either way it is read in UTC.

// stampOf reads a time kept as stamp writes it into t. One that is absent
// or not a stamp is an error, as it was when each reader parsed its own.
func stampOf(t *time.Time) sql.Scanner { return stampScan{t} }

// stampOrNil reads a stamp that may be absent into t: nil where the column
// is NULL or empty, as an action not yet done or a review not yet ended.
func stampOrNil(t **time.Time) sql.Scanner { return stampNilScan{t} }

// msOf reads a time kept as milliseconds since 1970 into t.
func msOf(t *time.Time) sql.Scanner { return msScan{t} }

type stampScan struct{ t *time.Time }

// Scan reads a stamp into the time.
func (s stampScan) Scan(v any) error {
	text, ok := textOf(v)
	if !ok {
		return fmt.Errorf("a time kept as %T, not as a stamp", v)
	}
	t, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return err
	}
	*s.t = t
	return nil
}

type stampNilScan struct{ t **time.Time }

// Scan reads a stamp into the time: nil for NULL, or for an empty one.
func (s stampNilScan) Scan(v any) error {
	*s.t = nil
	if text, ok := textOf(v); v == nil || ok && text == "" {
		return nil
	}
	var t time.Time
	if err := (stampScan{&t}).Scan(v); err != nil {
		return err
	}
	*s.t = &t
	return nil
}

type msScan struct{ t *time.Time }

// Scan reads whole milliseconds since 1970 into the time, in UTC.
func (s msScan) Scan(v any) error {
	ms, ok := v.(int64)
	if !ok {
		return fmt.Errorf("a time kept as %T, not as milliseconds", v)
	}
	*s.t = time.UnixMilli(ms).UTC()
	return nil
}

// textOf is a column's text, as the driver gives it. A column declared
// TEXT comes as text. What has no declared type, as MIN(at) has none, and
// reads as a time comes as a time.Time, which is written out again here:
// what database/sql did when each reader scanned into a string.
func textOf(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case []byte:
		return string(x), true
	case time.Time:
		return x.Format(time.RFC3339Nano), true
	}
	return "", false
}
