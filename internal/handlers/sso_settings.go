package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"

	"bureaucat/internal/store"
)

const (
	googleIssuer        = "https://accounts.google.com"
	maxSSOProviders     = 20
	maxSSOProviderName  = 50
	ssoDiscoveryTimeout = 10 * time.Second
)

var ssoSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// SSOProvider is one OIDC identity provider. Slug is immutable: it is part of
// the callback URL and is stored on users as auth_provider.
type SSOProvider struct {
	Slug           string   `json:"slug"`
	Name           string   `json:"name"`
	Enabled        bool     `json:"enabled"`
	IssuerURL      string   `json:"issuer_url"`
	ClientID       string   `json:"client_id"`
	ClientSecret   string   `json:"client_secret"`
	RedirectURI    string   `json:"redirect_uri"`
	AllowedDomains []string `json:"allowed_domains"`
	AccountURL     string   `json:"account_url"`
}

// SSOSettings holds all configured SSO providers.
type SSOSettings struct {
	Providers []SSOProvider `json:"providers"`
}

type legacySSOProvider struct {
	Enabled        bool     `json:"enabled"`
	ClientID       string   `json:"client_id"`
	ClientSecret   string   `json:"client_secret"`
	IssuerURL      string   `json:"issuer_url"`
	RedirectURI    string   `json:"redirect_uri"`
	AllowedDomains []string `json:"allowed_domains"`
}

type storedSSOSettings struct {
	Providers []SSOProvider      `json:"providers"`
	Google    *legacySSOProvider `json:"google"`
	Zitadel   *legacySSOProvider `json:"zitadel"`
}

// parseSSOSettings reads the stored setting, converting the legacy
// {google, zitadel} shape into providers that keep those slugs.
func parseSSOSettings(raw []byte) (SSOSettings, error) {
	var stored storedSSOSettings
	if err := json.Unmarshal(raw, &stored); err != nil {
		return SSOSettings{}, err
	}
	if stored.Providers != nil {
		return SSOSettings{Providers: stored.Providers}, nil
	}

	out := SSOSettings{Providers: []SSOProvider{}}
	if g := stored.Google; g != nil && (g.Enabled || g.ClientID != "") {
		out.Providers = append(out.Providers, SSOProvider{
			Slug: "google", Name: "Google", Enabled: g.Enabled, IssuerURL: googleIssuer,
			ClientID: g.ClientID, ClientSecret: g.ClientSecret, RedirectURI: g.RedirectURI,
			AllowedDomains: g.AllowedDomains,
		})
	}
	if z := stored.Zitadel; z != nil && (z.Enabled || z.ClientID != "") {
		accountURL := ""
		if z.IssuerURL != "" {
			accountURL = strings.TrimRight(z.IssuerURL, "/") + "/ui/console/users/me?id=general"
		}
		out.Providers = append(out.Providers, SSOProvider{
			Slug: "zitadel", Name: "Zitadel", Enabled: z.Enabled, IssuerURL: z.IssuerURL,
			ClientID: z.ClientID, ClientSecret: z.ClientSecret, RedirectURI: z.RedirectURI,
			AllowedDomains: z.AllowedDomains, AccountURL: accountURL,
		})
	}
	return out, nil
}

// loadSSOSettings returns the SSO settings, empty when none are stored.
func loadSSOSettings(ctx context.Context, q store.Querier) (SSOSettings, error) {
	setting, err := q.GetSetting(ctx, "sso")
	if errors.Is(err, pgx.ErrNoRows) {
		return SSOSettings{Providers: []SSOProvider{}}, nil
	}
	if err != nil {
		return SSOSettings{}, err
	}
	return parseSSOSettings(setting.Value)
}

func (s SSOSettings) find(slug string) (SSOProvider, bool) {
	for _, p := range s.Providers {
		if p.Slug == slug {
			return p, true
		}
	}
	return SSOProvider{}, false
}

func (s SSOSettings) masked() SSOSettings {
	out := SSOSettings{Providers: make([]SSOProvider, len(s.Providers))}
	for i, p := range s.Providers {
		p.ClientSecret = maskSecret(p.ClientSecret)
		out.Providers[i] = p
	}
	return out
}

// validateHTTPURL accepts https URLs, and http only for loopback hosts.
func validateHTTPURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return fmt.Errorf("must be a valid URL")
	}
	if u.Scheme == "http" {
		host := u.Hostname()
		if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return fmt.Errorf("must use https")
		}
	}
	return nil
}

// normalizeSSOProviders trims and validates providers in place. existing
// supplies secrets for masked or empty values, keyed by slug.
func normalizeSSOProviders(providers []SSOProvider, existing SSOSettings) error {
	if len(providers) > maxSSOProviders {
		return fmt.Errorf("at most %d SSO providers are allowed", maxSSOProviders)
	}
	seen := map[string]bool{}
	for i := range providers {
		p := &providers[i]
		p.Slug = strings.TrimSpace(p.Slug)
		p.Name = strings.TrimSpace(p.Name)
		p.IssuerURL = strings.TrimSpace(p.IssuerURL)
		p.ClientID = strings.TrimSpace(p.ClientID)
		p.AccountURL = strings.TrimSpace(p.AccountURL)

		if !ssoSlugPattern.MatchString(p.Slug) {
			return fmt.Errorf("invalid provider ID %q: use lowercase letters, digits and dashes (max 32)", p.Slug)
		}
		if seen[p.Slug] {
			return fmt.Errorf("duplicate provider ID %q", p.Slug)
		}
		seen[p.Slug] = true

		label := p.Slug
		if p.Name == "" {
			return fmt.Errorf("%s: display name is required", label)
		}
		if len([]rune(p.Name)) > maxSSOProviderName {
			return fmt.Errorf("%s: display name is too long", label)
		}
		label = p.Name

		if isSecretMasked(p.ClientSecret) {
			p.ClientSecret = ""
			if prev, ok := existing.find(p.Slug); ok {
				p.ClientSecret = prev.ClientSecret
			}
		}

		if p.IssuerURL != "" {
			if err := validateHTTPURL(p.IssuerURL); err != nil {
				return fmt.Errorf("%s: issuer URL %s", label, err)
			}
		}
		if p.AccountURL != "" {
			if err := validateHTTPURL(p.AccountURL); err != nil {
				return fmt.Errorf("%s: account URL %s", label, err)
			}
		}
		if p.Enabled && (p.IssuerURL == "" || p.ClientID == "" || p.ClientSecret == "") {
			return fmt.Errorf("%s: issuer URL, client ID and client secret are required", label)
		}

		domains, err := normalizeEmailDomains(p.AllowedDomains)
		if err != nil {
			return fmt.Errorf("%s: %s", label, err)
		}
		p.AllowedDomains = domains
	}
	return nil
}

// normalizeEmailDomains lowercases, trims, strips a leading "@" and dedupes.
func normalizeEmailDomains(domains []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, d := range domains {
		d = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(d)), "@")
		if d == "" || seen[d] {
			continue
		}
		if strings.ContainsAny(d, "@ \t/") || !strings.Contains(d, ".") || strings.HasPrefix(d, ".") || strings.HasSuffix(d, ".") {
			return nil, fmt.Errorf("invalid domain: %q", d)
		}
		seen[d] = true
		out = append(out, d)
	}
	return out, nil
}

// isEmailDomainAllowed reports whether email's domain is in allowed; an empty list allows all.
func isEmailDomainAllowed(email string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	at := strings.LastIndex(email, "@")
	if at < 0 {
		return false
	}
	domain := strings.ToLower(strings.TrimSpace(email[at+1:]))
	for _, d := range allowed {
		if domain == d {
			return true
		}
	}
	return false
}

// SSOProviderPublic is an enabled provider as shown on the sign-in page.
type SSOProviderPublic struct {
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	Brand      string `json:"brand" enums:"google,oidc"`
	AccountURL string `json:"account_url,omitempty"`
}

// SSOProvidersPublicResponse lists enabled providers without secrets.
type SSOProvidersPublicResponse struct {
	Providers []SSOProviderPublic `json:"providers"`
}

// GetSSOProviders returns the enabled SSO providers (public, no secrets).
//
//	@Summary		Get SSO providers
//	@Description	Returns the enabled SSO providers. Public endpoint, no secrets exposed.
//	@Tags			Settings
//	@Produce		json
//	@Success		200	{object}	SSOProvidersPublicResponse
//	@Router			/settings/sso [get]
func (h *SettingsHandler) GetSSOProviders(c *echo.Context) error {
	resp := SSOProvidersPublicResponse{Providers: []SSOProviderPublic{}}
	sso, err := loadSSOSettings(c.Request().Context(), h.store)
	if err != nil {
		return c.JSON(http.StatusOK, resp)
	}
	for _, p := range sso.Providers {
		if !p.Enabled {
			continue
		}
		brand := "oidc"
		if strings.TrimRight(p.IssuerURL, "/") == googleIssuer {
			brand = "google"
		}
		resp.Providers = append(resp.Providers, SSOProviderPublic{
			Slug: p.Slug, Name: p.Name, Brand: brand, AccountURL: p.AccountURL,
		})
	}
	return c.JSON(http.StatusOK, resp)
}

// GetSSOSettings returns the full SSO config with secrets masked (admin only).
//
//	@Summary		Get SSO settings
//	@Description	Returns all SSO providers with secrets masked. Requires admin role.
//	@Tags			Admin - Settings
//	@Produce		json
//	@Success		200	{object}	SSOSettings
//	@Security		BearerAuth
//	@Router			/admin/settings/sso [get]
func (h *SettingsHandler) GetSSOSettings(c *echo.Context) error {
	sso, err := loadSSOSettings(c.Request().Context(), h.store)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load SSO settings")
	}
	return c.JSON(http.StatusOK, sso.masked())
}

// UpdateSSOSettings replaces the SSO provider list (admin only).
//
//	@Summary		Update SSO settings
//	@Description	Replace the SSO provider list. Masked secrets are kept per provider ID. Newly enabled providers and changed issuers are checked via OIDC discovery. Requires admin role.
//	@Tags			Admin - Settings
//	@Accept			json
//	@Produce		json
//	@Param			body	body		SSOSettings	true	"SSO configuration"
//	@Success		200		{object}	SSOSettings
//	@Failure		400		{object}	ErrorResponse
//	@Failure		500		{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/admin/settings/sso [put]
func (h *SettingsHandler) UpdateSSOSettings(c *echo.Context) error {
	var req SSOSettings
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if req.Providers == nil {
		req.Providers = []SSOProvider{}
	}

	ctx := c.Request().Context()
	existing, err := loadSSOSettings(ctx, h.store)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load SSO settings")
	}
	if err := normalizeSSOProviders(req.Providers, existing); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}

	for _, p := range req.Providers {
		prev, ok := existing.find(p.Slug)
		if !p.Enabled || (ok && prev.Enabled && prev.IssuerURL == p.IssuerURL) {
			continue
		}
		dctx, cancel := context.WithTimeout(ctx, ssoDiscoveryTimeout)
		_, err := oidc.NewProvider(dctx, p.IssuerURL)
		cancel()
		if err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("%s: OIDC discovery failed for %s. Check the issuer URL", p.Name, p.IssuerURL))
		}
	}

	scheme := "https"
	if c.Request().TLS == nil {
		if proto := c.Request().Header.Get("X-Forwarded-Proto"); proto != "" {
			scheme = proto
		} else {
			scheme = "http"
		}
	}
	baseURL := scheme + "://" + c.Request().Host
	for i := range req.Providers {
		req.Providers[i].RedirectURI = baseURL + "/api/v1/auth/sso/" + req.Providers[i].Slug + "/callback"
	}

	value, err := json.Marshal(req)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to marshal settings")
	}
	if _, err := h.store.UpsertSetting(ctx, store.UpsertSettingParams{Key: "sso", Value: value}); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update SSO settings")
	}
	return c.JSON(http.StatusOK, req.masked())
}
