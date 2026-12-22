// This file is part of MinIO Console Server
// Copyright (c) 2023 MinIO, Inc.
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
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/go-openapi/runtime/middleware"
	"github.com/minio/console/api/operations"
	release "github.com/minio/console/api/operations/release"
	"github.com/minio/console/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
)

// A GitHub releases list, newest first: a draft, two releases, the current one
// and an older one (fork note 36).
const gitHubReleasesJSON = `[
 {"tag_name":"RELEASE.5","name":"draft","draft":true,"body":"not yet"},
 {"tag_name":"RELEASE.4","name":"Four","html_url":"https://github.com/aursu/minio/releases/tag/RELEASE.4","published_at":"2026-12-04T00:00:00Z","body":"Security fix in batch expire"},
 {"tag_name":"RELEASE.3","name":"Three","body":"Console links"},
 {"tag_name":"RELEASE.2","name":"Two","body":"current"},
 {"tag_name":"RELEASE.1","name":"One","body":"older, Security"}
]`

type ReleasesTestSuite struct {
	suite.Suite
	assert        *assert.Assertions
	currentServer string
	isServerSet   bool
	getServer     *httptest.Server
	withError     bool
	lastPath      string
	lastAccept    string
}

func (suite *ReleasesTestSuite) SetupSuite() {
	suite.assert = assert.New(suite.T())
	suite.getServer = httptest.NewServer(http.HandlerFunc(suite.getHandler))
	suite.currentServer, suite.isServerSet = os.LookupEnv(releaseServiceHostEnvVar)
	os.Setenv(releaseServiceHostEnvVar, suite.getServer.URL)
}

func (suite *ReleasesTestSuite) TearDownSuite() {
	suite.getServer.Close()
	if suite.isServerSet {
		os.Setenv(releaseServiceHostEnvVar, suite.currentServer)
	} else {
		os.Unsetenv(releaseServiceHostEnvVar)
	}
}

func (suite *ReleasesTestSuite) getHandler(w http.ResponseWriter, r *http.Request) {
	suite.lastPath = r.URL.RequestURI()
	suite.lastAccept = r.Header.Get("Accept")
	if suite.withError {
		w.WriteHeader(400)
		return
	}
	w.WriteHeader(200)
	fmt.Fprint(w, gitHubReleasesJSON)
}

func (suite *ReleasesTestSuite) list(repo string, current, search, filter *string) middleware.Responder {
	api := &operations.ConsoleAPI{}
	registerReleasesHandlers(api)
	params := release.NewListReleasesParams()
	params.HTTPRequest = &http.Request{}
	params.Repo = repo
	params.Current = current
	params.Search = search
	params.Filter = filter
	return api.ReleaseListReleasesHandler.Handle(params, &models.Principal{})
}

func releaseTags(resp *release.ListReleasesOK) []string {
	var t []string
	for _, r := range resp.Payload.Results {
		t = append(t, r.Metadata.TagName)
	}
	return t
}

func (suite *ReleasesTestSuite) TestRegisterReleasesHandlers() {
	api := &operations.ConsoleAPI{}
	suite.assert.Nil(api.ReleaseListReleasesHandler)
	registerReleasesHandlers(api)
	suite.assert.NotNil(api.ReleaseListReleasesHandler)
}

func (suite *ReleasesTestSuite) TestGetReleasesWithError() {
	suite.withError = true
	defer func() { suite.withError = false }()
	_, ok := suite.list("minio", nil, nil, nil).(*release.ListReleasesDefault)
	suite.assert.True(ok)
}

func (suite *ReleasesTestSuite) TestGetReleasesFromGitHub() {
	resp, ok := suite.list("minio", nil, nil, nil).(*release.ListReleasesOK)
	suite.Require().True(ok)
	suite.assert.Equal("/repos/aursu/minio/releases?per_page=100", suite.lastPath)
	suite.assert.Equal("application/vnd.github+json", suite.lastAccept)
	suite.assert.Equal([]string{"RELEASE.4", "RELEASE.3", "RELEASE.2", "RELEASE.1"}, releaseTags(resp))
	first := resp.Payload.Results[0]
	suite.assert.Equal("Four", first.Metadata.Name)
	suite.assert.Equal("https://github.com/aursu/minio/releases/tag/RELEASE.4", first.Metadata.HTMLURL)
	suite.assert.Equal("2026-12-04T00:00:00Z", first.Metadata.PublishedAt)
	suite.assert.Equal("Security fix in batch expire", first.NotesContent)
}

func (suite *ReleasesTestSuite) TestGetReleasesNewerThanCurrent() {
	current := "RELEASE.2"
	resp, ok := suite.list("aursu/mc", &current, nil, nil).(*release.ListReleasesOK)
	suite.Require().True(ok)
	suite.assert.Equal("/repos/aursu/mc/releases?per_page=100", suite.lastPath)
	suite.assert.Equal([]string{"RELEASE.4", "RELEASE.3"}, releaseTags(resp))
}

func (suite *ReleasesTestSuite) TestGetReleasesSearch() {
	search := "security"
	resp, ok := suite.list("minio/console", nil, &search, nil).(*release.ListReleasesOK)
	suite.Require().True(ok)
	suite.assert.Equal("/repos/aursu/console/releases?per_page=100", suite.lastPath)
	suite.assert.Equal([]string{"RELEASE.4", "RELEASE.1"}, releaseTags(resp))
}

func (suite *ReleasesTestSuite) TestGetReleasesRefused() {
	filter := "security"
	for _, c := range []struct {
		repo   string
		filter *string
	}{
		{"", nil}, {"kes", nil}, {"other/minio", nil}, {"aursu/minio/x", nil}, {"minio", &filter},
	} {
		suite.lastPath = ""
		_, ok := suite.list(c.repo, nil, nil, c.filter).(*release.ListReleasesDefault)
		suite.assert.True(ok, c.repo)
		f := ""
		if c.filter != nil {
			f = *c.filter
		}
		_, err := releaseList(context.Background(), c.repo, "", "", f)
		suite.Require().NotNil(err, c.repo)
		suite.assert.Equal(400, err.Code, c.repo)
		suite.assert.Empty(suite.lastPath, "no request for %q", c.repo)
	}
}

func TestReleases(t *testing.T) {
	suite.Run(t, new(ReleasesTestSuite))
}
