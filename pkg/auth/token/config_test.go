// This file is part of MinIO Console Server
// Copyright (c) 2026 MinIO, Inc.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <http://www.gnu.org/licenses/>.

package token

import (
	"testing"
	"time"
)

func TestParseSessionDuration(t *testing.T) {
	ok := map[string]time.Duration{
		"12h":   12 * time.Hour,
		"90m":   90 * time.Minute,
		"3600s": time.Hour,
		"7d":    7 * 24 * time.Hour,
		"1d12h": 36 * time.Hour,
		"0d30m": 30 * time.Minute,
		"365d":  365 * 24 * time.Hour,
	}
	ok["\t2d\n"] = 48 * time.Hour // surrounding whitespace is trimmed
	for in, want := range ok {
		got, err := ParseSessionDuration(in)
		if err != nil || got != want {
			t.Errorf("ParseSessionDuration(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "0", "0d", "-1d", "-5m", "d", "7days", "1.5d", "7D", "x", "1d1d", "99999999d", "1d-12h"} {
		if got, err := ParseSessionDuration(in); err == nil {
			t.Errorf("ParseSessionDuration(%q) = %v, want an error", in, got)
		}
	}
}

func TestGetConsoleSTSDuration(t *testing.T) {
	cases := map[string]time.Duration{
		"":     12 * time.Hour,
		"8h":   8 * time.Hour,
		"7d":   7 * 24 * time.Hour,
		"nope": 12 * time.Hour,
		"-1h":  12 * time.Hour,
	}
	for v, want := range cases {
		t.Setenv(ConsoleSTSDuration, v)
		if got := GetConsoleSTSDuration(); got != want {
			t.Errorf("%s=%q: GetConsoleSTSDuration() = %v, want %v", ConsoleSTSDuration, v, got, want)
		}
		_, set := ConsoleSTSDurationFromEnv()
		if wantSet := v == "8h" || v == "7d"; set != wantSet {
			t.Errorf("%s=%q: ConsoleSTSDurationFromEnv set = %v, want %v", ConsoleSTSDuration, v, set, wantSet)
		}
	}
}
