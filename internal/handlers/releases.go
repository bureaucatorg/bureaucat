package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v5"

	"bureaucat/internal/buildinfo"
)

const (
	updatesURL      = "https://releases.bureaucat.org/api/v1/updates"
	updatesAppKey   = "bureaucat"
	updatesInterval = time.Hour
	updatesTimeout  = 5 * time.Second
)

type Release struct {
	Version   string `json:"version"`
	Date      string `json:"date"`
	URL       string `json:"url"`
	Changelog string `json:"changelog"`
}

type ReleasesResponse struct {
	CurrentVersion string    `json:"current_version"`
	Update         *Release  `json:"update"`
	Releases       []Release `json:"releases"`
}

type updatesPayload struct {
	Update *struct {
		ReleaseVersion string `json:"release_version"`
		ReleaseDate    string `json:"release_date"`
		URL            string `json:"url"`
		Description    string `json:"description"`
	} `json:"update"`
	Releases []Release `json:"releases"`
}

type ReleasesHandler struct {
	client *http.Client
	mu     sync.RWMutex
	cached *updatesPayload
}

func NewReleasesHandler() *ReleasesHandler {
	return &ReleasesHandler{client: &http.Client{Timeout: updatesTimeout}}
}

// Run checks for updates now and then every hour; a failed check keeps the last good answer.
func (h *ReleasesHandler) Run(ctx context.Context) {
	ticker := time.NewTicker(updatesInterval)
	defer ticker.Stop()
	for {
		h.refresh(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (h *ReleasesHandler) refresh(ctx context.Context) {
	payload, err := h.fetch(ctx)
	if err != nil {
		var se statusError
		if errors.As(err, &se) && se == http.StatusNotFound {
			log.Printf("releases: %s returned 404, check the app key and domain", updatesURL)
		}
		return
	}
	h.mu.Lock()
	h.cached = payload
	h.mu.Unlock()
}

type statusError int

func (e statusError) Error() string { return fmt.Sprintf("status %d", int(e)) }

func (h *ReleasesHandler) fetch(ctx context.Context) (*updatesPayload, error) {
	ctx, cancel := context.WithTimeout(ctx, updatesTimeout)
	defer cancel()

	q := url.Values{"key": {updatesAppKey}, "v": {buildinfo.Version}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, updatesURL+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", fmt.Sprintf("Bureaucat/%s (%s; %s)", buildinfo.Version, runtime.GOOS, runtime.GOARCH))

	resp, err := h.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, statusError(resp.StatusCode)
	}

	var payload updatesPayload
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	return &payload, nil
}

// ListReleases serves the cached update check; any failure reads as "no update".
func (h *ReleasesHandler) ListReleases(c *echo.Context) error {
	h.mu.RLock()
	cached := h.cached
	h.mu.RUnlock()
	return c.JSON(http.StatusOK, buildReleasesResponse(buildinfo.Version, cached))
}

func buildReleasesResponse(current string, p *updatesPayload) ReleasesResponse {
	res := ReleasesResponse{CurrentVersion: current, Releases: []Release{}}
	if p == nil || len(p.Releases) == 0 {
		return res
	}

	if p.Update != nil && !isDevVersion(current) {
		if cmp, ok := compareVersions(p.Update.ReleaseVersion, current); ok && cmp > 0 {
			res.Update = &Release{
				Version:   p.Update.ReleaseVersion,
				Date:      p.Update.ReleaseDate,
				URL:       p.Update.URL,
				Changelog: p.Update.Description,
			}
			for _, r := range p.Releases {
				if cmp, ok := compareVersions(r.Version, current); ok && cmp > 0 {
					res.Releases = append(res.Releases, r)
				}
			}
			return res
		}
	}

	res.Releases = append(res.Releases, p.Releases[0])
	return res
}

func isDevVersion(v string) bool {
	return v == "dev" || strings.HasSuffix(v, "-dev")
}

type semver struct {
	core [3]int
	pre  []string
}

func parseSemver(s string) (semver, bool) {
	var v semver
	s, _, _ = strings.Cut(strings.TrimPrefix(strings.TrimSpace(s), "v"), "+")
	core, pre, hasPre := strings.Cut(s, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v.core[i] = n
	}
	if hasPre {
		v.pre = strings.Split(pre, ".")
	}
	return v, true
}

// compareVersions orders two semver strings; ok is false when either does not parse.
func compareVersions(a, b string) (int, bool) {
	va, okA := parseSemver(a)
	vb, okB := parseSemver(b)
	if !okA || !okB {
		return 0, false
	}
	for i := range va.core {
		if va.core[i] != vb.core[i] {
			return sign(va.core[i] - vb.core[i]), true
		}
	}
	switch {
	case len(va.pre) == 0 && len(vb.pre) == 0:
		return 0, true
	case len(va.pre) == 0:
		return 1, true
	case len(vb.pre) == 0:
		return -1, true
	}
	for i := 0; i < len(va.pre) && i < len(vb.pre); i++ {
		if c := comparePreIdent(va.pre[i], vb.pre[i]); c != 0 {
			return c, true
		}
	}
	return sign(len(va.pre) - len(vb.pre)), true
}

func comparePreIdent(a, b string) int {
	na, errA := strconv.Atoi(a)
	nb, errB := strconv.Atoi(b)
	switch {
	case errA == nil && errB == nil:
		return sign(na - nb)
	case errA == nil:
		return -1
	case errB == nil:
		return 1
	}
	return strings.Compare(a, b)
}

func sign(n int) int {
	switch {
	case n > 0:
		return 1
	case n < 0:
		return -1
	}
	return 0
}
