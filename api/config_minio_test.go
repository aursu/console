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

package api

import (
	"fmt"
	"sync"
	"testing"

	"github.com/minio/console/pkg/auth/idp/oauth2"
)

// The MinIO server may set the configuration again while the console serves
// logins (fork note 26): readers see either configuration whole, never a
// torn one, and the race detector finds no unsynchronised access.
func TestSetMinIOConfigWhileServing(t *testing.T) {
	t.Cleanup(func() { minIOConfigValue.Store(nil) })

	minIOConfigValue.Store(nil)
	if got := minIOConfig().OpenIDProviders; len(got) != 0 {
		t.Fatalf("providers before the server set any: %v", got)
	}

	// A server that still assigns the deprecated variable before the
	// console starts.
	saved := GlobalMinIOConfig
	t.Cleanup(func() { GlobalMinIOConfig = saved })
	GlobalMinIOConfig = MinIOConfig{OpenIDProviders: oauth2.OpenIDPCfg{"old": {DisplayName: "provider old"}}}
	if _, ok := minIOConfig().OpenIDProviders["old"]; !ok {
		t.Fatal("GlobalMinIOConfig not read when SetMinIOConfig was not called")
	}

	// SetMinIOConfig takes precedence over the variable.
	SetMinIOConfig(MinIOConfig{})
	if len(minIOConfig().OpenIDProviders) != 0 {
		t.Fatal("GlobalMinIOConfig read after SetMinIOConfig")
	}

	var readers sync.WaitGroup
	stop := make(chan struct{})
	for range 4 {
		readers.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				// As the login and logout handlers do.
				for name, p := range minIOConfig().OpenIDProviders {
					if p.DisplayName != "provider "+name {
						t.Errorf("provider %q: display name %q", name, p.DisplayName)
						return
					}
				}
			}
		})
	}

	for i := range 200 {
		providers := oauth2.OpenIDPCfg{}
		for j := range i%5 + 1 {
			name := fmt.Sprintf("idp-%d", j)
			providers[name] = oauth2.ProviderConfig{DisplayName: "provider " + name}
		}
		SetMinIOConfig(MinIOConfig{OpenIDProviders: providers})
	}
	close(stop)
	readers.Wait()

	last := minIOConfig().OpenIDProviders
	// The last configuration set (i = 199) has 199%5+1 = 5 providers.
	if len(last) != 5 {
		t.Fatalf("last configuration has %d providers, want 5", len(last))
	}
}
