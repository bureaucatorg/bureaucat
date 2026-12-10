package handlers

import (
	"strings"
	"testing"
)

func TestParseSSOSettingsLegacy(t *testing.T) {
	raw := []byte(`{
		"google": {"enabled": true, "client_id": "g-id", "client_secret": "g-secret", "redirect_uri": "https://x/api/v1/auth/sso/google/callback", "allowed_domains": ["example.com"]},
		"zitadel": {"enabled": false, "client_id": "z-id", "client_secret": "z-secret", "issuer_url": "https://idp.example.com/", "redirect_uri": "", "allowed_domains": []}
	}`)
	got, err := parseSSOSettings(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got.Providers) != 2 {
		t.Fatalf("got %d providers, want 2", len(got.Providers))
	}
	g, z := got.Providers[0], got.Providers[1]
	if g.Slug != "google" || g.IssuerURL != googleIssuer || !g.Enabled || g.ClientSecret != "g-secret" || g.AllowedDomains[0] != "example.com" {
		t.Errorf("google not converted: %+v", g)
	}
	if z.Slug != "zitadel" || z.IssuerURL != "https://idp.example.com/" || z.Enabled || z.AccountURL != "https://idp.example.com/ui/console/users/me?id=general" {
		t.Errorf("zitadel not converted: %+v", z)
	}
}

func TestParseSSOSettingsLegacySkipsUnconfigured(t *testing.T) {
	got, err := parseSSOSettings([]byte(`{"google": {"enabled": false, "client_id": ""}, "zitadel": {"enabled": false}}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Providers == nil || len(got.Providers) != 0 {
		t.Fatalf("got %+v, want empty non-nil list", got.Providers)
	}
}

func TestParseSSOSettingsCurrent(t *testing.T) {
	got, err := parseSSOSettings([]byte(`{"providers": [{"slug": "authentik", "name": "Authentik", "enabled": true}]}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got.Providers) != 1 || got.Providers[0].Slug != "authentik" {
		t.Fatalf("got %+v", got.Providers)
	}
}

func validProvider() SSOProvider {
	return SSOProvider{
		Slug: "authentik", Name: " Authentik ", Enabled: true,
		IssuerURL: "https://auth.example.com/application/o/bureaucat/", ClientID: "id", ClientSecret: "secret",
		AllowedDomains: []string{"Example.com"},
	}
}

func TestNormalizeSSOProviders(t *testing.T) {
	ps := []SSOProvider{validProvider()}
	if err := normalizeSSOProviders(ps, SSOSettings{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ps[0].Name != "Authentik" || ps[0].AllowedDomains[0] != "example.com" {
		t.Errorf("not normalized: %+v", ps[0])
	}
	if ps[0].IssuerURL != "https://auth.example.com/application/o/bureaucat/" {
		t.Errorf("issuer trailing slash must be kept, got %q", ps[0].IssuerURL)
	}
}

func TestNormalizeSSOProvidersKeepsMaskedSecret(t *testing.T) {
	existing := SSOSettings{Providers: []SSOProvider{{Slug: "authentik", ClientSecret: "stored-secret"}}}
	p := validProvider()
	p.ClientSecret = maskSecret("stored-secret")
	ps := []SSOProvider{p}
	if err := normalizeSSOProviders(ps, existing); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ps[0].ClientSecret != "stored-secret" {
		t.Errorf("got secret %q, want stored-secret", ps[0].ClientSecret)
	}

	other := validProvider()
	other.Slug = "other"
	other.ClientSecret = ""
	if err := normalizeSSOProviders([]SSOProvider{other}, existing); err == nil {
		t.Error("secret must not carry over to a different slug")
	}
}

func TestNormalizeSSOProvidersRejects(t *testing.T) {
	cases := map[string]func(p *SSOProvider){
		"bad slug":       func(p *SSOProvider) { p.Slug = "Has Space" },
		"slug too long":  func(p *SSOProvider) { p.Slug = strings.Repeat("a", 33) },
		"empty name":     func(p *SSOProvider) { p.Name = " " },
		"http issuer":    func(p *SSOProvider) { p.IssuerURL = "http://auth.example.com" },
		"js account url": func(p *SSOProvider) { p.AccountURL = "javascript:alert(1)" },
		"missing issuer": func(p *SSOProvider) { p.IssuerURL = "" },
		"missing client": func(p *SSOProvider) { p.ClientID = "" },
		"bad domain":     func(p *SSOProvider) { p.AllowedDomains = []string{"localhost"} },
	}
	for name, mutate := range cases {
		p := validProvider()
		mutate(&p)
		if err := normalizeSSOProviders([]SSOProvider{p}, SSOSettings{}); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}

	if err := normalizeSSOProviders([]SSOProvider{validProvider(), validProvider()}, SSOSettings{}); err == nil {
		t.Error("duplicate slug: expected error")
	}

	local := validProvider()
	local.IssuerURL = "http://localhost:8080"
	if err := normalizeSSOProviders([]SSOProvider{local}, SSOSettings{}); err != nil {
		t.Errorf("http on localhost should be allowed: %v", err)
	}

	disabled := validProvider()
	disabled.Enabled = false
	disabled.ClientID = ""
	if err := normalizeSSOProviders([]SSOProvider{disabled}, SSOSettings{}); err != nil {
		t.Errorf("disabled provider may be incomplete: %v", err)
	}
}
