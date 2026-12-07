package handlers

import "testing"

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
		ok   bool
	}{
		{"v0.19.0", "0.19.0", 0, true},
		{"v0.19.0", "v0.18.1", 1, true},
		{"v0.9.0", "v0.10.0", -1, true},
		{"v1.0.0", "v1.0.0-rc.1", 1, true},
		{"v1.0.0-rc.2", "v1.0.0-rc.10", -1, true},
		{"v1.0.0-alpha", "v1.0.0-alpha.1", -1, true},
		{"v1.0.0-1", "v1.0.0-alpha", -1, true},
		{"dev", "v1.0.0", 0, false},
		{"v1.0", "v1.0.0", 0, false},
	}
	for _, c := range cases {
		got, ok := compareVersions(c.a, c.b)
		if got != c.want || ok != c.ok {
			t.Errorf("compareVersions(%q, %q) = %d, %v; want %d, %v", c.a, c.b, got, ok, c.want, c.ok)
		}
	}
}

func payloadFor(update string, versions ...string) *updatesPayload {
	p := &updatesPayload{}
	if update != "" {
		p.Update = &struct {
			ReleaseVersion string `json:"release_version"`
			ReleaseDate    string `json:"release_date"`
			URL            string `json:"url"`
			Description    string `json:"description"`
		}{ReleaseVersion: update}
	}
	for _, v := range versions {
		p.Releases = append(p.Releases, Release{Version: v})
	}
	return p
}

func versionsOf(rs []Release) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.Version
	}
	return out
}

func TestBuildReleasesResponse(t *testing.T) {
	cases := []struct {
		name       string
		current    string
		payload    *updatesPayload
		wantUpdate string
		want       []string
	}{
		{"no cache", "0.19.0", nil, "", []string{}},
		{"no releases", "0.19.0", payloadFor(""), "", []string{}},
		{"update skips current", "0.17.0", payloadFor("v0.19.0", "v0.19.0", "v0.18.1", "v0.18.0", "v0.17.0"), "v0.19.0", []string{"v0.19.0", "v0.18.1", "v0.18.0"}},
		{"up to date shows latest notes", "0.19.0", payloadFor("v0.19.0", "v0.19.0"), "", []string{"v0.19.0"}},
		{"ahead of latest", "0.20.0", payloadFor("v0.19.0", "v0.19.0"), "", []string{"v0.19.0"}},
		{"unrecognised v gets full history", "0.18.1", payloadFor("v0.19.0", "v0.19.0", "v0.18.1", "v0.18.0"), "v0.19.0", []string{"v0.19.0"}},
		{"dev build shows latest only", "0.18.0-dev", payloadFor("v0.19.0", "v0.19.0", "v0.18.1"), "", []string{"v0.19.0"}},
		{"plain dev", "dev", payloadFor("v0.19.0", "v0.19.0", "v0.18.1"), "", []string{"v0.19.0"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := buildReleasesResponse(c.current, c.payload)
			gotUpdate := ""
			if res.Update != nil {
				gotUpdate = res.Update.Version
			}
			if gotUpdate != c.wantUpdate {
				t.Errorf("update = %q, want %q", gotUpdate, c.wantUpdate)
			}
			got := versionsOf(res.Releases)
			if len(got) != len(c.want) {
				t.Fatalf("releases = %v, want %v", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("releases = %v, want %v", got, c.want)
				}
			}
		})
	}
}
