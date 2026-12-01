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
	"strings"
)

type ConsoleTransport struct {
	Transport http.RoundTripper
	ClientIP  string
}

func (t *ConsoleTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.ClientIP != "" {
		// MinIO reads the client address from the one forwarding header it is
		// configured to trust (api trusted_proxy_header), so set all three.
		// Set, not Add: the request is the console's own.
		req.Header.Set(xForwardedFor, t.ClientIP)
		req.Header.Set(xRealIP, t.ClientIP)
		req.Header.Set(forwarded, forwardedFor(t.ClientIP))
	}
	return t.Transport.RoundTrip(req)
}

// PrepareSTSClientTransport :
func PrepareSTSClientTransport(clientIP string) *ConsoleTransport {
	return &ConsoleTransport{
		Transport: GlobalTransport,
		ClientIP:  clientIP,
	}
}

// PrepareConsoleHTTPClient returns an http.Client with custom configurations need it by *credentials.STSAssumeRole
// custom configurations include the use of CA certificates
func PrepareConsoleHTTPClient(clientIP string) *http.Client {
	// Return http client with default configuration
	return &http.Client{
		Transport: PrepareSTSClientTransport(clientIP),
	}
}

// forwardedFor returns the "for" parameter of a Forwarded element for an IP
// address; IPv6 is bracketed and quoted (RFC 7239, section 6).
func forwardedFor(addr string) string {
	if !strings.ContainsRune(addr, ':') {
		return "for=" + addr
	}
	return `for="[` + strings.Trim(addr, "[]") + `]"`
}
