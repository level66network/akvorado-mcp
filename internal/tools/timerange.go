package tools

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	defaultRange = time.Hour
	day          = 24 * time.Hour
	maxDays      = 10 * 365
)

type timeInput struct {
	Last  string `json:"last,omitempty" jsonschema:"range ending now, like 15m, 6h or 7d (default 1h); do not combine with start or end"`
	Start string `json:"start,omitempty" jsonschema:"start of the range, RFC 3339 like 2026-03-01T14:00:00Z"`
	End   string `json:"end,omitempty" jsonschema:"end of the range, RFC 3339 (default now)"`
}

func (in timeInput) resolve(now time.Time) (start, end time.Time, err error) {
	now = now.UTC().Truncate(time.Second)
	if in.Start == "" && in.End == "" {
		length := defaultRange
		if in.Last != "" {
			if length, err = ParseLength(in.Last); err != nil {
				return start, end, err
			}
		}
		return now.Add(-length), now, nil
	}
	if in.Last != "" {
		return start, end, errors.New("use either last or start/end, not both")
	}
	if in.Start == "" {
		return start, end, errors.New("end needs a start")
	}
	if start, err = parseTimestamp("start", in.Start); err != nil {
		return start, end, err
	}
	end = now
	if in.End != "" {
		if end, err = parseTimestamp("end", in.End); err != nil {
			return start, end, err
		}
	}
	if !end.After(start) {
		return start, end, errors.New("end must be after start")
	}
	return start, end, nil
}

// ParseLength accepts Go durations and a number of days, like "7d".
func ParseLength(value string) (time.Duration, error) {
	invalid := fmt.Errorf("invalid duration %q: want a positive value like 15m, 6h or 7d", value)
	if number, isDays := strings.CutSuffix(value, "d"); isDays {
		days, err := strconv.Atoi(number)
		if err != nil || days <= 0 || days > maxDays {
			return 0, invalid
		}
		return time.Duration(days) * day, nil
	}
	length, err := time.ParseDuration(value)
	if err != nil || length <= 0 {
		return 0, invalid
	}
	return length, nil
}

func parseTimestamp(field, value string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid %s %q: want RFC 3339 like 2026-03-01T14:00:00Z", field, value)
	}
	return parsed.UTC(), nil
}
