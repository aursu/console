// This file is part of MinIO Console Server
// Copyright (c) 2021 MinIO, Inc.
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
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/minio/console/pkg/auth/utils"
	"github.com/minio/pkg/v3/env"
)

const defaultConsoleSTSDuration = 12 * time.Hour

// ParseSessionDuration reads a session duration: a Go duration ("12h",
// "90m"), or a number of days, alone or followed by a Go duration ("7d",
// "1d12h"). The server passes MINIO_BROWSER_SESSION_DURATION on as
// CONSOLE_STS_DURATION, and its users write days (fork note 32).
func ParseSessionDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	var days time.Duration
	if i := strings.IndexByte(s, 'd'); i > 0 {
		n, err := strconv.ParseUint(s[:i], 10, 16)
		if err != nil {
			return 0, fmt.Errorf("invalid duration %q", s)
		}
		days = time.Duration(n) * 24 * time.Hour
		s = s[i+1:]
	}
	var rest time.Duration
	if s != "" {
		var err error
		if rest, err = time.ParseDuration(s); err != nil {
			return 0, err
		}
		if rest < 0 {
			return 0, fmt.Errorf("duration must be positive")
		}
	}
	if d := days + rest; d > 0 {
		return d, nil
	}
	return 0, fmt.Errorf("duration must be positive")
}

var logInvalidSTSDuration sync.Once

// ConsoleSTSDurationFromEnv returns CONSOLE_STS_DURATION and true when it
// is set to a valid duration. An invalid value is logged once and counts
// as not set.
func ConsoleSTSDurationFromEnv() (time.Duration, bool) {
	v := env.Get(ConsoleSTSDuration, "")
	if v == "" {
		return 0, false
	}
	d, err := ParseSessionDuration(v)
	if err != nil {
		logInvalidSTSDuration.Do(func() {
			log.Printf("console: %s (MINIO_BROWSER_SESSION_DURATION) %q is not a duration (%v): using %v",
				ConsoleSTSDuration, v, err, defaultConsoleSTSDuration)
		})
		return 0, false
	}
	return d, true
}

// GetConsoleSTSDuration returns the session duration: CONSOLE_STS_DURATION,
// or 12h when it is not set or not valid. For an OpenID session that can
// be renewed it is the longest session from sign-in (fork note 32).
func GetConsoleSTSDuration() time.Duration {
	if d, ok := ConsoleSTSDurationFromEnv(); ok {
		return d
	}
	return defaultConsoleSTSDuration
}

var defaultPBKDFPassphrase = utils.RandomCharString(64)

// GetPBKDFPassphrase returns passphrase for the pbkdf2 function used to encrypt JWT payload
func GetPBKDFPassphrase() string {
	return env.Get(ConsolePBKDFPassphrase, defaultPBKDFPassphrase)
}

var defaultPBKDFSalt = utils.RandomCharString(64)

// GetPBKDFSalt returns salt for the pbkdf2 function used to encrypt JWT payload
func GetPBKDFSalt() string {
	return env.Get(ConsolePBKDFSalt, defaultPBKDFSalt)
}
