package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"bureaucat/internal/auth"
	"bureaucat/internal/branding"
	"bureaucat/internal/mailer"
	"bureaucat/internal/notifications"
	"bureaucat/internal/notifier"
	"bureaucat/internal/store"
)

// SettingsHandler handles application settings endpoints.
type SettingsHandler struct {
	store store.Querier
}

// NewSettingsHandler creates a new settings handler.
func NewSettingsHandler(store store.Querier) *SettingsHandler {
	return &SettingsHandler{store: store}
}

// BrandingResponse is the API response for branding settings.
type BrandingResponse struct {
	Enabled    bool    `json:"enabled"`
	AppName    string  `json:"app_name"`
	LogoURL    *string `json:"logo_url"`
	FaviconURL *string `json:"favicon_url"`
}

// UpdateBrandingRequest is the request to update branding settings.
type UpdateBrandingRequest struct {
	Enabled bool   `json:"enabled"`
	AppName string `json:"app_name"`
}

func optionalURL(a branding.Asset, img *branding.Image) *string {
	if u := branding.URL(a, img); u != "" {
		return &u
	}
	return nil
}

func (h *SettingsHandler) brandingResponse(ctx context.Context) BrandingResponse {
	s := branding.LoadSettings(ctx, h.store)
	return BrandingResponse{
		Enabled:    s.Enabled,
		AppName:    s.AppName,
		LogoURL:    optionalURL(branding.AssetLogo, branding.LoadImage(ctx, h.store, branding.AssetLogo)),
		FaviconURL: optionalURL(branding.AssetFavicon, branding.LoadImage(ctx, h.store, branding.AssetFavicon)),
	}
}

// GetBranding returns the current branding settings.
// This endpoint is public so the frontend can display the correct app name and logo.
//
//	@Summary		Get branding
//	@Description	Returns the current branding settings. Public endpoint.
//	@Tags			Settings
//	@Produce		json
//	@Success		200	{object}	BrandingResponse
//	@Router			/settings/branding [get]
func (h *SettingsHandler) GetBranding(c *echo.Context) error {
	return c.JSON(http.StatusOK, h.brandingResponse(c.Request().Context()))
}

// GetBrandingAsset serves the uploaded logo or favicon. Public so sign-in and emails can use it.
//
//	@Summary		Get branding logo or favicon
//	@Description	Serves the uploaded logo or favicon image. Public endpoint.
//	@Tags			Settings
//	@Produce		png
//	@Param			asset	path	string	true	"logo or favicon"
//	@Success		200
//	@Failure		404	{object}	ErrorResponse
//	@Router			/settings/branding/{asset} [get]
func (h *SettingsHandler) GetBrandingAsset(c *echo.Context) error {
	asset := branding.Asset(c.Param("asset"))
	if !asset.Valid() {
		return echo.NewHTTPError(http.StatusNotFound, "not found")
	}
	img := branding.LoadImage(c.Request().Context(), h.store, asset)
	if img == nil {
		return echo.NewHTTPError(http.StatusNotFound, "not found")
	}
	hdr := c.Response().Header()
	hdr.Set("Cache-Control", "public, max-age=86400")
	hdr.Set("ETag", `"`+img.Hash+`"`)
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if c.Request().Header.Get("If-None-Match") == `"`+img.Hash+`"` {
		return c.NoContent(http.StatusNotModified)
	}
	return c.Blob(http.StatusOK, img.ContentType, img.Data)
}

// UpdateBranding updates the branding settings (admin only).
//
//	@Summary		Update branding
//	@Description	Update branding settings. Requires admin role.
//	@Tags			Admin - Settings
//	@Accept			json
//	@Produce		json
//	@Param			body	body		UpdateBrandingRequest	true	"Branding settings"
//	@Success		200		{object}	BrandingResponse
//	@Failure		400		{object}	ErrorResponse
//	@Failure		500		{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/admin/settings/branding [put]
func (h *SettingsHandler) UpdateBranding(c *echo.Context) error {
	var req UpdateBrandingRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	req.AppName = strings.TrimSpace(req.AppName)
	if req.AppName == "" {
		req.AppName = branding.DefaultName
	}

	ctx := c.Request().Context()

	value, err := json.Marshal(branding.Settings{Enabled: req.Enabled, AppName: req.AppName})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to marshal settings")
	}

	_, err = h.store.UpsertSetting(ctx, store.UpsertSettingParams{
		Key:   "branding",
		Value: value,
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update settings")
	}

	return c.JSON(http.StatusOK, h.brandingResponse(ctx))
}

// UploadBrandingAsset replaces the logo (PNG) or favicon (PNG/ICO) (admin only).
//
//	@Summary		Upload branding logo or favicon
//	@Description	Multipart upload in field "file". Logo: PNG up to 256 KB. Favicon: PNG or ICO up to 64 KB. Requires admin role.
//	@Tags			Admin - Settings
//	@Accept			multipart/form-data
//	@Produce		json
//	@Param			asset	path		string	true	"logo or favicon"
//	@Param			file	formData	file	true	"Image file"
//	@Success		200		{object}	BrandingResponse
//	@Failure		400		{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/admin/settings/branding/{asset} [put]
func (h *SettingsHandler) UploadBrandingAsset(c *echo.Context) error {
	asset := branding.Asset(c.Param("asset"))
	if !asset.Valid() {
		return echo.NewHTTPError(http.StatusNotFound, "not found")
	}
	fh, err := c.FormFile("file")
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "file is required")
	}
	f, err := fh.Open()
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "failed to read file")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(asset.MaxBytes())+1))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "failed to read file")
	}

	img, err := branding.NewImage(asset, data)
	if err != nil {
		if asset == branding.AssetLogo {
			return echo.NewHTTPError(http.StatusBadRequest, "logo must be a PNG up to 256 KB")
		}
		return echo.NewHTTPError(http.StatusBadRequest, "favicon must be a PNG or ICO up to 64 KB")
	}

	ctx := c.Request().Context()
	if err := branding.SaveImage(ctx, h.store, asset, img); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to save image")
	}
	return c.JSON(http.StatusOK, h.brandingResponse(ctx))
}

// RemoveBrandingAsset clears the logo or favicon (admin only).
//
//	@Summary		Remove branding logo or favicon
//	@Tags			Admin - Settings
//	@Produce		json
//	@Param			asset	path		string	true	"logo or favicon"
//	@Success		200		{object}	BrandingResponse
//	@Security		BearerAuth
//	@Router			/admin/settings/branding/{asset} [delete]
func (h *SettingsHandler) RemoveBrandingAsset(c *echo.Context) error {
	asset := branding.Asset(c.Param("asset"))
	if !asset.Valid() {
		return echo.NewHTTPError(http.StatusNotFound, "not found")
	}
	ctx := c.Request().Context()
	if err := branding.RemoveImage(ctx, h.store, asset); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to remove image")
	}
	return c.JSON(http.StatusOK, h.brandingResponse(ctx))
}

// --- Signup Settings ---

// SignupSettings represents the signup configuration.
type SignupSettings struct {
	Enabled bool `json:"enabled"`
}

// GetSignupSettings returns whether public signups are enabled.
// This endpoint is public so the frontend can hide the signup page when disabled.
func (h *SettingsHandler) GetSignupSettings(c *echo.Context) error {
	ctx := c.Request().Context()

	setting, err := h.store.GetSetting(ctx, "signup")
	if err != nil {
		// Default: signups are enabled
		return c.JSON(http.StatusOK, SignupSettings{Enabled: true})
	}

	var signup SignupSettings
	if err := json.Unmarshal(setting.Value, &signup); err != nil {
		return c.JSON(http.StatusOK, SignupSettings{Enabled: true})
	}

	return c.JSON(http.StatusOK, signup)
}

// UpdateSignupSettings updates the signup settings (admin only).
func (h *SettingsHandler) UpdateSignupSettings(c *echo.Context) error {
	var req SignupSettings
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	ctx := c.Request().Context()

	value, err := json.Marshal(req)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to marshal settings")
	}

	_, err = h.store.UpsertSetting(ctx, store.UpsertSettingParams{
		Key:   "signup",
		Value: value,
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update settings")
	}

	return c.JSON(http.StatusOK, req)
}

// IsSignupEnabled checks if public signups are enabled (used by auth handler).
func (h *SettingsHandler) IsSignupEnabled(ctx context.Context) bool {
	setting, err := h.store.GetSetting(ctx, "signup")
	if err != nil {
		return true // Default: enabled
	}

	var signup SignupSettings
	if err := json.Unmarshal(setting.Value, &signup); err != nil {
		return true
	}

	return signup.Enabled
}

// --- Search Settings ---

// GetSearchSettings returns the search typo tolerance (admin only).
func (h *SettingsHandler) GetSearchSettings(c *echo.Context) error {
	return c.JSON(http.StatusOK, store.LoadSearchSettings(c.Request().Context(), h.store))
}

// UpdateSearchSettings sets the trigram threshold for typo-tolerant search (admin only).
// Lower values tolerate more typos; higher values match more strictly.
func (h *SettingsHandler) UpdateSearchSettings(c *echo.Context) error {
	var req store.SearchSettings
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if req.TypoThreshold < store.MinTypoThreshold || req.TypoThreshold > store.MaxTypoThreshold {
		return echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("typo_threshold must be between %.1f and %.1f", store.MinTypoThreshold, store.MaxTypoThreshold))
	}
	value, err := json.Marshal(req)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to marshal settings")
	}
	if _, err := h.store.UpsertSetting(c.Request().Context(), store.UpsertSettingParams{Key: store.SearchSettingsKey, Value: value}); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update settings")
	}
	return c.JSON(http.StatusOK, req)
}

// --- Dashboard Message ---

const maxDashboardMessageLen = 20000

// DashboardMessage is rich-text HTML shown under the dashboard greeting; empty hides it.
type DashboardMessage struct {
	Content string `json:"content"`
}

// GetDashboardMessage returns the admin-configured dashboard message.
//
//	@Summary		Get dashboard message
//	@Tags			Settings
//	@Produce		json
//	@Success		200	{object}	DashboardMessage
//	@Security		BearerAuth
//	@Router			/settings/dashboard_message [get]
func (h *SettingsHandler) GetDashboardMessage(c *echo.Context) error {
	var msg DashboardMessage
	if setting, err := h.store.GetSetting(c.Request().Context(), "dashboard_message"); err == nil {
		_ = json.Unmarshal(setting.Value, &msg)
	}
	return c.JSON(http.StatusOK, msg)
}

// UpdateDashboardMessage replaces the dashboard message (admin only).
func (h *SettingsHandler) UpdateDashboardMessage(c *echo.Context) error {
	var req DashboardMessage
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	req.Content = strings.TrimSpace(req.Content)
	if req.Content == "<p></p>" {
		req.Content = ""
	}
	if len(req.Content) > maxDashboardMessageLen {
		return echo.NewHTTPError(http.StatusBadRequest, "dashboard message is too long")
	}

	value, err := json.Marshal(req)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to marshal settings")
	}
	if _, err := h.store.UpsertSetting(c.Request().Context(), store.UpsertSettingParams{
		Key:   "dashboard_message",
		Value: value,
	}); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update settings")
	}
	return c.JSON(http.StatusOK, req)
}

// --- SSO Settings ---

// SSOProviderConfig represents configuration for a single SSO provider.
type SSOProviderConfig struct {
	Enabled        bool     `json:"enabled"`
	ClientID       string   `json:"client_id"`
	ClientSecret   string   `json:"client_secret"`
	IssuerURL      string   `json:"issuer_url,omitempty"` // Zitadel only
	RedirectURI    string   `json:"redirect_uri"`
	AllowedDomains []string `json:"allowed_domains"`
}

// SSOSettings holds all SSO provider configs.
type SSOSettings struct {
	Google  SSOProviderConfig `json:"google"`
	Zitadel SSOProviderConfig `json:"zitadel"`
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

// SSOProvidersPublicResponse is the public response showing only which providers are enabled.
type SSOProvidersPublicResponse struct {
	Google     bool   `json:"google"`
	Zitadel    bool   `json:"zitadel"`
	ZitadelURL string `json:"zitadel_url,omitempty"`
}

// GetSSOProviders returns which SSO providers are enabled (public, no secrets).
//
//	@Summary		Get SSO providers
//	@Description	Returns which SSO providers are enabled. Public endpoint, no secrets exposed.
//	@Tags			Settings
//	@Produce		json
//	@Success		200	{object}	SSOProvidersPublicResponse
//	@Router			/settings/sso [get]
func (h *SettingsHandler) GetSSOProviders(c *echo.Context) error {
	ctx := c.Request().Context()

	setting, err := h.store.GetSetting(ctx, "sso")
	if err != nil {
		return c.JSON(http.StatusOK, SSOProvidersPublicResponse{
			Google:  false,
			Zitadel: false,
		})
	}

	var sso SSOSettings
	if err := json.Unmarshal(setting.Value, &sso); err != nil {
		return c.JSON(http.StatusOK, SSOProvidersPublicResponse{
			Google:  false,
			Zitadel: false,
		})
	}

	resp := SSOProvidersPublicResponse{
		Google:  sso.Google.Enabled,
		Zitadel: sso.Zitadel.Enabled,
	}
	if sso.Zitadel.Enabled && sso.Zitadel.IssuerURL != "" {
		resp.ZitadelURL = sso.Zitadel.IssuerURL
	}
	return c.JSON(http.StatusOK, resp)
}

// GetSSOSettings returns the full SSO config with secrets masked (admin only).
//
//	@Summary		Get SSO settings
//	@Description	Returns full SSO configuration with secrets masked. Requires admin role.
//	@Tags			Admin - Settings
//	@Produce		json
//	@Success		200	{object}	SSOSettings
//	@Security		BearerAuth
//	@Router			/admin/settings/sso [get]
func (h *SettingsHandler) GetSSOSettings(c *echo.Context) error {
	ctx := c.Request().Context()

	setting, err := h.store.GetSetting(ctx, "sso")
	if err != nil {
		return c.JSON(http.StatusOK, SSOSettings{})
	}

	var sso SSOSettings
	if err := json.Unmarshal(setting.Value, &sso); err != nil {
		return c.JSON(http.StatusOK, SSOSettings{})
	}

	// Mask secrets before returning
	sso.Google.ClientSecret = maskSecret(sso.Google.ClientSecret)
	sso.Zitadel.ClientSecret = maskSecret(sso.Zitadel.ClientSecret)

	return c.JSON(http.StatusOK, sso)
}

// UpdateSSOSettings saves the SSO configuration (admin only).
//
//	@Summary		Update SSO settings
//	@Description	Update SSO provider configuration. Masked secrets are preserved. Requires admin role.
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

	ctx := c.Request().Context()

	// Load existing settings to preserve secrets if masked/empty
	var existing SSOSettings
	setting, err := h.store.GetSetting(ctx, "sso")
	if err == nil {
		_ = json.Unmarshal(setting.Value, &existing)
	}

	// Preserve existing secrets if the new value is masked or empty
	if isSecretMasked(req.Google.ClientSecret) {
		req.Google.ClientSecret = existing.Google.ClientSecret
	}
	if isSecretMasked(req.Zitadel.ClientSecret) {
		req.Zitadel.ClientSecret = existing.Zitadel.ClientSecret
	}

	// Validate: if enabled, required fields must be set
	if req.Google.Enabled {
		if req.Google.ClientID == "" || req.Google.ClientSecret == "" {
			return echo.NewHTTPError(http.StatusBadRequest, "Google SSO requires client_id and client_secret")
		}
	}
	if req.Zitadel.Enabled {
		if req.Zitadel.ClientID == "" || req.Zitadel.ClientSecret == "" || req.Zitadel.IssuerURL == "" {
			return echo.NewHTTPError(http.StatusBadRequest, "Zitadel SSO requires client_id, client_secret, and issuer_url")
		}
	}

	if req.Google.AllowedDomains, err = normalizeEmailDomains(req.Google.AllowedDomains); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Google: "+err.Error())
	}
	if req.Zitadel.AllowedDomains, err = normalizeEmailDomains(req.Zitadel.AllowedDomains); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Zitadel: "+err.Error())
	}

	// Auto-generate redirect URIs from request host
	scheme := "https"
	if c.Request().TLS == nil {
		// Check X-Forwarded-Proto header
		if proto := c.Request().Header.Get("X-Forwarded-Proto"); proto != "" {
			scheme = proto
		} else {
			scheme = "http"
		}
	}
	host := c.Request().Host
	baseURL := scheme + "://" + host

	req.Google.RedirectURI = baseURL + "/api/v1/auth/sso/google/callback"
	req.Zitadel.RedirectURI = baseURL + "/api/v1/auth/sso/zitadel/callback"

	value, err := json.Marshal(req)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to marshal settings")
	}

	_, err = h.store.UpsertSetting(ctx, store.UpsertSettingParams{
		Key:   "sso",
		Value: value,
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update SSO settings")
	}

	// Return with secrets masked
	req.Google.ClientSecret = maskSecret(req.Google.ClientSecret)
	req.Zitadel.ClientSecret = maskSecret(req.Zitadel.ClientSecret)

	return c.JSON(http.StatusOK, req)
}

// LoadSSOSettings loads the SSO config from the database (used by OAuth handler).
func (h *SettingsHandler) LoadSSOSettings(c *echo.Context) (*SSOSettings, error) {
	setting, err := h.store.GetSetting(c.Request().Context(), "sso")
	if err != nil {
		return nil, err
	}

	var sso SSOSettings
	if err := json.Unmarshal(setting.Value, &sso); err != nil {
		return nil, err
	}
	return &sso, nil
}

// --- Mattermost Settings ---

// MattermostSettings represents the Mattermost integration configuration.
type MattermostSettings struct {
	Enabled          bool   `json:"enabled"`
	ServerURL        string `json:"server_url"`
	BotToken         string `json:"bot_token"`
	AssistantEnabled bool   `json:"assistant_enabled"`
	AppURL           string `json:"app_url"`
}

// MattermostResponse is the API response for Mattermost settings (token masked).
type MattermostResponse struct {
	Enabled          bool   `json:"enabled"`
	ServerURL        string `json:"server_url"`
	BotToken         string `json:"bot_token"`
	AssistantEnabled bool   `json:"assistant_enabled"`
	AppURL           string `json:"app_url"`
}

// GetMattermostSettings returns the Mattermost integration config with token masked (admin only).
//
//	@Summary		Get Mattermost settings
//	@Description	Returns Mattermost integration configuration with bot token masked. Requires admin role.
//	@Tags			Admin - Settings
//	@Produce		json
//	@Success		200	{object}	MattermostResponse
//	@Security		BearerAuth
//	@Router			/admin/settings/mattermost [get]
func (h *SettingsHandler) GetMattermostSettings(c *echo.Context) error {
	ctx := c.Request().Context()

	setting, err := h.store.GetSetting(ctx, "mattermost")
	if err != nil {
		return c.JSON(http.StatusOK, MattermostResponse{})
	}

	var mm MattermostSettings
	if err := json.Unmarshal(setting.Value, &mm); err != nil {
		return c.JSON(http.StatusOK, MattermostResponse{})
	}

	return c.JSON(http.StatusOK, MattermostResponse{
		Enabled:          mm.Enabled,
		ServerURL:        mm.ServerURL,
		BotToken:         maskSecret(mm.BotToken),
		AssistantEnabled: mm.AssistantEnabled,
		AppURL:           mm.AppURL,
	})
}

// UpdateMattermostSettings saves the Mattermost integration configuration (admin only).
//
//	@Summary		Update Mattermost settings
//	@Description	Update Mattermost integration configuration. Masked tokens are preserved. Requires admin role.
//	@Tags			Admin - Settings
//	@Accept			json
//	@Produce		json
//	@Param			body	body		MattermostSettings	true	"Mattermost configuration"
//	@Success		200		{object}	MattermostResponse
//	@Failure		400		{object}	ErrorResponse
//	@Failure		500		{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/admin/settings/mattermost [put]
func (h *SettingsHandler) UpdateMattermostSettings(c *echo.Context) error {
	var req MattermostSettings
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	ctx := c.Request().Context()

	// Load existing settings to preserve token if masked
	var existing MattermostSettings
	setting, err := h.store.GetSetting(ctx, "mattermost")
	if err == nil {
		_ = json.Unmarshal(setting.Value, &existing)
	}

	if isSecretMasked(req.BotToken) {
		req.BotToken = existing.BotToken
	}

	// Validate: if enabled, required fields must be set
	if req.Enabled {
		if req.ServerURL == "" || req.BotToken == "" {
			return echo.NewHTTPError(http.StatusBadRequest, "Mattermost requires server_url and bot_token")
		}
	}
	req.AppURL = strings.TrimSpace(req.AppURL)
	if req.AssistantEnabled || req.AppURL != "" {
		u, err := url.Parse(req.AppURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return echo.NewHTTPError(http.StatusBadRequest, "app_url must be an absolute http(s) URL")
		}
	}

	value, err := json.Marshal(req)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to marshal settings")
	}

	_, err = h.store.UpsertSetting(ctx, store.UpsertSettingParams{
		Key:   "mattermost",
		Value: value,
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update Mattermost settings")
	}

	return c.JSON(http.StatusOK, MattermostResponse{
		Enabled:          req.Enabled,
		ServerURL:        req.ServerURL,
		BotToken:         maskSecret(req.BotToken),
		AssistantEnabled: req.AssistantEnabled,
		AppURL:           req.AppURL,
	})
}

// TestMattermostConnection tests the Mattermost bot connection (admin only).
//
//	@Summary		Test Mattermost connection
//	@Description	Tests the Mattermost bot connection using the saved settings. Requires admin role.
//	@Tags			Admin - Settings
//	@Produce		json
//	@Success		200	{object}	MessageResponse
//	@Failure		400	{object}	ErrorResponse
//	@Failure		500	{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/admin/settings/mattermost/test [post]
func (h *SettingsHandler) TestMattermostConnection(c *echo.Context) error {
	ctx := c.Request().Context()

	setting, err := h.store.GetSetting(ctx, "mattermost")
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Mattermost not configured")
	}

	var mm MattermostSettings
	if err := json.Unmarshal(setting.Value, &mm); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to parse Mattermost settings")
	}

	if !mm.Enabled || mm.ServerURL == "" || mm.BotToken == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "Mattermost is not configured or not enabled")
	}

	notif := notifierFromSettings(mm)
	if err := notif.TestConnection(ctx); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "connection failed: "+err.Error())
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "connection successful"})
}

// LoadMattermostSettings loads the Mattermost config from the database.
func (h *SettingsHandler) LoadMattermostSettings(ctx context.Context) (*MattermostSettings, error) {
	setting, err := h.store.GetSetting(ctx, "mattermost")
	if err != nil {
		return nil, err
	}

	var mm MattermostSettings
	if err := json.Unmarshal(setting.Value, &mm); err != nil {
		return nil, err
	}
	return &mm, nil
}

// --- SMTP Settings ---

// GetSMTPSettings returns the SMTP config with the password masked (admin only).
//
//	@Summary		Get SMTP settings
//	@Description	Returns SMTP email configuration with password masked. Requires admin role.
//	@Tags			Admin - Settings
//	@Produce		json
//	@Success		200	{object}	mailer.Settings
//	@Security		BearerAuth
//	@Router			/admin/settings/smtp [get]
func (h *SettingsHandler) GetSMTPSettings(c *echo.Context) error {
	cfg, err := mailer.Load(c.Request().Context(), h.store)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load SMTP settings")
	}
	if cfg.Port == 0 {
		cfg.Port = 587
	}
	if cfg.TLSMode == "" {
		cfg.TLSMode = mailer.TLSModeStartTLS
	}
	cfg.Password = maskSecret(cfg.Password)
	return c.JSON(http.StatusOK, cfg)
}

// UpdateSMTPSettings saves the SMTP config (admin only).
//
//	@Summary		Update SMTP settings
//	@Description	Update SMTP email configuration. A masked password is preserved. Requires admin role.
//	@Tags			Admin - Settings
//	@Accept			json
//	@Produce		json
//	@Param			body	body		mailer.Settings	true	"SMTP configuration"
//	@Success		200		{object}	mailer.Settings
//	@Failure		400		{object}	ErrorResponse
//	@Failure		500		{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/admin/settings/smtp [put]
func (h *SettingsHandler) UpdateSMTPSettings(c *echo.Context) error {
	var req mailer.Settings
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	ctx := c.Request().Context()

	existing, err := mailer.Load(ctx, h.store)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load SMTP settings")
	}
	if isSecretMasked(req.Password) && req.Username != "" {
		req.Password = existing.Password
	}
	if req.Username == "" {
		req.Password = ""
	}

	if req.Enabled {
		if err := req.Validate(); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid SMTP settings: "+err.Error())
		}
	}

	value, err := json.Marshal(req)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to marshal settings")
	}

	if _, err := h.store.UpsertSetting(ctx, store.UpsertSettingParams{
		Key:   mailer.SettingKey,
		Value: value,
	}); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update SMTP settings")
	}

	req.Password = maskSecret(req.Password)
	return c.JSON(http.StatusOK, req)
}

// TestSMTPRequest picks the test email recipient (empty means the requesting admin) and
// template: "connection" (default) or an activity type to preview that notification email.
type TestSMTPRequest struct {
	To       string `json:"to"`
	Template string `json:"template"`
}

// TestSMTPSettings sends a test email to the given address using the saved settings.
//
//	@Summary		Send test email
//	@Description	Sends a test email to the given address (default: current admin) using the saved SMTP settings. Requires admin role.
//	@Tags			Admin - Settings
//	@Accept			json
//	@Produce		json
//	@Param			body	body		TestSMTPRequest	false	"Recipient"
//	@Success		200	{object}	MessageResponse
//	@Failure		400	{object}	ErrorResponse
//	@Failure		500	{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/admin/settings/smtp/test [post]
func (h *SettingsHandler) TestSMTPSettings(c *echo.Context) error {
	ctx := c.Request().Context()

	cfg, err := mailer.Load(ctx, h.store)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load SMTP settings")
	}
	if !cfg.Enabled {
		return echo.NewHTTPError(http.StatusBadRequest, "SMTP is not configured or not enabled")
	}

	var req TestSMTPRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	userID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}
	user, err := h.store.GetUserByID(ctx, userID)
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "user not found")
	}

	to := strings.TrimSpace(req.To)
	if to == "" {
		to = user.Email
	}
	addr, err := mail.ParseAddress(to)
	if err != nil || addr.Name != "" {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid recipient email address")
	}

	var msg mailer.Message
	brand := branding.Load(ctx, h.store)
	if req.Template == "" || req.Template == "connection" {
		msg, err = notifications.TestEmail(cfg, brand, addr.Address, user.FirstName, user.LastName)
	} else {
		msg, err = notifications.SampleEmail(cfg, brand, addr.Address, req.Template, user.FirstName, user.LastName)
	}
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid email template")
	}

	if err := mailer.Send(ctx, cfg, msg); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "failed to send test email: "+err.Error())
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "test email sent to " + addr.Address})
}

// maskSecret replaces all but the last 4 characters with asterisks.
func maskSecret(secret string) string {
	if secret == "" {
		return ""
	}
	if len(secret) <= 4 {
		return "****"
	}
	return strings.Repeat("*", len(secret)-4) + secret[len(secret)-4:]
}

// isSecretMasked returns true if the secret is empty or contains the mask pattern.
func isSecretMasked(secret string) bool {
	return secret == "" || strings.HasPrefix(secret, "****")
}

// notifierFromSettings creates a MattermostNotifier from settings.
func notifierFromSettings(mm MattermostSettings) *notifier.MattermostNotifier {
	return notifier.NewMattermostNotifier(notifier.MattermostConfig{
		ServerURL: mm.ServerURL,
		BotToken:  mm.BotToken,
		AppURL:    mm.AppURL,
	})
}
