package tools

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestCurrentTime(t *testing.T) {
	fixed := time.Date(2026, 12, 2, 10, 6, 56, 0, time.UTC)
	tool := newCurrentTime(func() time.Time { return fixed })

	cases := []struct {
		name      string
		args      string
		wantParts []string
		wantErr   bool
	}{
		{
			name: "default UTC",
			args: `{}`,
			wantParts: []string{
				"UTC: 2026-12-02T10:06:56Z",
				"Date: 2026-12-02",
				"Filename stamp (UTC): 2026-12-02-1006",
				"Unix: 1796206016",
			},
		},
		{
			name: "explicit UTC",
			args: `{"timezone":"UTC"}`,
			wantParts: []string{
				"UTC: 2026-12-02T10:06:56Z",
				"Filename stamp (UTC): 2026-12-02-1006",
			},
		},
		{
			name: "IANA timezone",
			args: `{"timezone":"Europe/Copenhagen"}`,
			wantParts: []string{
				"UTC: 2026-12-02T10:06:56Z",
				"Local (Europe/Copenhagen): 2026-12-02T11:06:56+01:00",
			},
		},
		{
			name:    "invalid timezone",
			args:    `{"timezone":"Not/A_Zone"}`,
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tool.Call(context.Background(), tc.args)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			out, ok := got.(string)
			if !ok {
				t.Fatalf("expected string output, got %T (%v)", got, got)
			}
			for _, part := range tc.wantParts {
				if !strings.Contains(out, part) {
					t.Errorf("output %q missing %q", out, part)
				}
			}
		})
	}
}
