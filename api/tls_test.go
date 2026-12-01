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

package api

import (
	"net/http"
	"testing"
)

type recordTransport struct{ req *http.Request }

func (r *recordTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r.req = req
	return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Request: req}, nil
}

// The console must pass its client's address in every forwarding header:
// MinIO reads only the one it is configured to trust.
func TestConsoleTransportForwardingHeaders(t *testing.T) {
	for _, tc := range []struct{ clientIP, forwarded string }{
		{"192.0.2.1", "for=192.0.2.1"},
		{"2001:db8::1", `for="[2001:db8::1]"`},
		{"[2001:db8::1]", `for="[2001:db8::1]"`},
	} {
		rec := &recordTransport{}
		tr := &ConsoleTransport{Transport: rec, ClientIP: tc.clientIP}
		req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:9000/", nil)
		req.Header.Set(xForwardedFor, "203.0.113.7")
		if _, err := tr.RoundTrip(req); err != nil {
			t.Fatal(err)
		}
		h := rec.req.Header
		if got := h.Values(xForwardedFor); len(got) != 1 || got[0] != tc.clientIP {
			t.Errorf("%s: X-Forwarded-For %q", tc.clientIP, got)
		}
		if got := h.Values(xRealIP); len(got) != 1 || got[0] != tc.clientIP {
			t.Errorf("%s: X-Real-IP %q", tc.clientIP, got)
		}
		if got := h.Values(forwarded); len(got) != 1 || got[0] != tc.forwarded {
			t.Errorf("%s: Forwarded %q, want %q", tc.clientIP, got, tc.forwarded)
		}
	}

	// No client address: no header.
	rec := &recordTransport{}
	req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:9000/", nil)
	if _, err := (&ConsoleTransport{Transport: rec}).RoundTrip(req); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{xForwardedFor, xRealIP, forwarded} {
		if v := rec.req.Header.Values(k); len(v) != 0 {
			t.Errorf("empty client: %s %q", k, v)
		}
	}
}
