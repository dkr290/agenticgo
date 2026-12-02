package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"
)

type currentTimeArgs struct {
	Timezone string `json:"timezone,omitempty" jsonschema:"Optional IANA timezone name (e.g. 'Europe/Copenhagen', 'UTC'). Defaults to UTC."`
}

// NewCurrentTime creates the always-on current_time core tool. It returns the
// current UTC timestamp (plus an optional IANA timezone conversion) in-process
// without spawning a subprocess, so agents can reliably obtain timestamps even
// when bubblewrap/exec sandboxing is unavailable.
func NewCurrentTime() tool.FuncTool {
	return newCurrentTime(time.Now)
}

func newCurrentTime(now func() time.Time) tool.FuncTool {
	return functool.MustNew(functool.Config{
		Name: "current_time",
		Description: "Return the current UTC date and time (RFC3339, date, filename-safe stamp " +
			"YYYY-MM-DD-HHMM, and Unix seconds), optionally converted to an IANA timezone. " +
			"Use this instead of running `date` via exec.",
	}, func(_ context.Context, args currentTimeArgs) (string, error) {
		utc := now().UTC()
		var b strings.Builder
		fmt.Fprintf(&b, "UTC: %s\n", utc.Format(time.RFC3339))
		fmt.Fprintf(&b, "Date: %s\n", utc.Format("2006-01-02"))
		fmt.Fprintf(&b, "Filename stamp (UTC): %s\n", utc.Format("2006-01-02-1504"))
		fmt.Fprintf(&b, "Unix: %d", utc.Unix())

		tz := strings.TrimSpace(args.Timezone)
		if tz != "" && !strings.EqualFold(tz, "UTC") {
			loc, err := time.LoadLocation(tz)
			if err != nil {
				return "", fmt.Errorf("invalid timezone %q: %w", tz, err)
			}
			fmt.Fprintf(&b, "\nLocal (%s): %s", tz, utc.In(loc).Format(time.RFC3339))
		}
		return b.String(), nil
	})
}
