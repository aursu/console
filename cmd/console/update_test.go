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

package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// getLatestRelease reads the aursu/console release (fork note 36): the tag of
// the latest release, a clear error while none exists, and no tag from an
// error page.
func TestGetLatestRelease(t *testing.T) {
	saved := consoleLatestReleaseURL
	defer func() { consoleLatestReleaseURL = saved }()
	if saved != "https://api.github.com/repos/aursu/console/releases/latest" {
		t.Fatalf("release URL %s, want aursu/console", saved)
	}
	if consoleDownloadURL != "https://github.com/aursu/console/releases/download" {
		t.Fatalf("download URL %s, want aursu/console", consoleDownloadURL)
	}
	for _, c := range []struct {
		status  int
		body    string
		tag     string
		noRel   bool
		wantErr bool
	}{
		{http.StatusOK, `{"tag_name":"v1.7.7-aursu.1"}`, "v1.7.7-aursu.1", false, false},
		{http.StatusNotFound, `{"message":"Not Found"}`, "", true, true},
		{http.StatusForbidden, `{"tag_name":"v9.9.9"}`, "", false, true},
		{http.StatusOK, `{"message":"no tag"}`, "", false, true},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			fmt.Fprint(w, c.body)
		}))
		consoleLatestReleaseURL = srv.URL
		tag, err := getLatestRelease(http.DefaultTransport)
		srv.Close()
		if tag != c.tag || (err != nil) != c.wantErr || errors.Is(err, errNoConsoleRelease) != c.noRel {
			t.Errorf("status %d: tag %q, err %v; want tag %q, error %v, no-release %v",
				c.status, tag, err, c.tag, c.wantErr, c.noRel)
		}
	}
}
