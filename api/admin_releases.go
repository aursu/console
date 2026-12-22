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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/minio/console/pkg/utils"

	"github.com/go-openapi/runtime/middleware"
	"github.com/minio/console/api/operations"
	release "github.com/minio/console/api/operations/release"
	"github.com/minio/console/models"
	"github.com/minio/pkg/v3/env"
)

// The release list comes from the GitHub releases of the aursu forks, not from
// MinIO Inc.'s release service (fork note 36). RELEASE_SERVICE_HOST overrides
// the GitHub API base URL.
var (
	releaseServiceHostEnvVar  = "RELEASE_SERVICE_HOST"
	defaultReleaseServiceHost = "https://api.github.com"
	releaseRepoOwner          = "aursu"
	releaseRepos              = []string{"minio", "mc", "console"}
)

var (
	errReleaseRepo   = errors.New("repo must be one of minio, mc, console")
	errReleaseFilter = errors.New("filter is not supported")
)

func registerReleasesHandlers(api *operations.ConsoleAPI) {
	api.ReleaseListReleasesHandler = release.ListReleasesHandlerFunc(func(params release.ListReleasesParams, session *models.Principal) middleware.Responder {
		resp, err := GetReleaseListResponse(session, params)
		if err != nil {
			return release.NewListReleasesDefault(err.Code).WithPayload(err.APIError)
		}
		return release.NewListReleasesOK().WithPayload(resp)
	})
}

func GetReleaseListResponse(_ *models.Principal, params release.ListReleasesParams) (*models.ReleaseListResponse, *CodedAPIError) {
	ctx, cancel := context.WithCancel(params.HTTPRequest.Context())
	defer cancel()
	repo := params.Repo
	currentRelease := ""
	if params.Current != nil {
		currentRelease = *params.Current
	}
	search := ""
	if params.Search != nil {
		search = *params.Search
	}
	filter := ""
	if params.Filter != nil {
		filter = *params.Filter
	}
	ctx = context.WithValue(ctx, utils.ContextClientIP, getClientIP(params.HTTPRequest))
	return releaseList(ctx, repo, currentRelease, search, filter)
}

func releaseList(ctx context.Context, repo, currentRelease, search, filter string) (*models.ReleaseListResponse, *CodedAPIError) {
	name, err := releaseRepoName(repo)
	if err == nil && filter != "" {
		err = errReleaseFilter
	}
	if err != nil {
		return nil, &CodedAPIError{Code: http.StatusBadRequest, APIError: &models.APIError{
			Message: ErrBadRequest.Error(), DetailedMessage: err.Error(),
		}}
	}
	clientIP := utils.ClientIPFromContext(ctx)
	releases, err := getReleases(getReleaseServiceURL(name), currentRelease, search, clientIP)
	if err != nil {
		return nil, ErrorWithContext(ctx, err)
	}
	return releases, nil
}

// releaseRepoName accepts "minio", "mc" or "console", alone or after "aursu/"
// or "minio/"; the console does not fetch the releases of any other repository.
func releaseRepoName(repo string) (string, error) {
	name := repo
	if owner, rest, ok := strings.Cut(repo, "/"); ok {
		if owner != releaseRepoOwner && owner != "minio" {
			return "", errReleaseRepo
		}
		name = rest
	}
	for _, r := range releaseRepos {
		if name == r {
			return name, nil
		}
	}
	return "", errReleaseRepo
}

func getReleaseServiceURL(name string) string {
	host := strings.TrimSuffix(env.Get(releaseServiceHostEnvVar, defaultReleaseServiceHost), "/")
	return fmt.Sprintf("%s/repos/%s/%s/releases", host, releaseRepoOwner, name)
}

// gitHubRelease is a release as the GitHub API returns it: the metadata the
// model already mirrors, and the release notes.
type gitHubRelease struct {
	models.ReleaseMetadata
	Body string `json:"body"`
}

// getReleases lists the newest 100 published releases, newest first. With
// currentRelease it keeps those newer than that tag; with search, those whose
// name, tag or notes contain it (case ignored).
func getReleases(endpoint, currentRelease, search, clientIP string) (*models.ReleaseListResponse, error) {
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.URL.RawQuery = url.Values{"per_page": {"100"}}.Encode()
	req.Header.Set("Accept", "application/vnd.github+json")

	client := GetConsoleHTTPClient(clientIP)
	client.Timeout = time.Second * 5

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("error getting releases: %s", resp.Status)
	}
	var list []gitHubRelease
	if err = json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, err
	}
	search = strings.ToLower(search)
	rl := &models.ReleaseListResponse{Results: []*models.ReleaseInfo{}}
	for i := range list {
		r := &list[i]
		if currentRelease != "" && r.TagName == currentRelease {
			break
		}
		if r.Draft {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(r.Name+"\n"+r.TagName+"\n"+r.Body), search) {
			continue
		}
		meta := r.ReleaseMetadata
		rl.Results = append(rl.Results, &models.ReleaseInfo{Metadata: &meta, NotesContent: r.Body})
	}
	return rl, nil
}
