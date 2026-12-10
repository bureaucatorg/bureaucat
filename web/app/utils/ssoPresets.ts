export interface SSOPreset {
  id: string;
  name: string;
  slug: string;
  issuer: string;
  issuerPlaceholder: string;
  hint: string;
  accountURL?: (issuer: string) => string;
}

const trimSlash = (s: string) => s.replace(/\/+$/, "");
const origin = (s: string) => {
  try {
    return new URL(s).origin;
  } catch {
    return "";
  }
};

export const SSO_PRESETS: SSOPreset[] = [
  {
    id: "google",
    name: "Google",
    slug: "google",
    issuer: "https://accounts.google.com",
    issuerPlaceholder: "https://accounts.google.com",
    hint: "Create an OAuth client ID (web application) in Google Cloud Console under APIs & Services > Credentials.",
    accountURL: () => "https://myaccount.google.com/",
  },
  {
    id: "microsoft",
    name: "Microsoft Entra ID",
    slug: "microsoft",
    issuer: "",
    issuerPlaceholder: "https://login.microsoftonline.com/<tenant-id>/v2.0",
    hint: "Register an app in Entra ID > App registrations. Replace <tenant-id> with your directory (tenant) ID.",
    accountURL: () => "https://myaccount.microsoft.com/",
  },
  {
    id: "okta",
    name: "Okta",
    slug: "okta",
    issuer: "",
    issuerPlaceholder: "https://<your-org>.okta.com",
    hint: "Create an OIDC web app integration in Okta. Use your org URL, or https://<your-org>.okta.com/oauth2/default for the default authorization server.",
    accountURL: (issuer) => (origin(issuer) ? `${origin(issuer)}/enduser/settings` : ""),
  },
  {
    id: "auth0",
    name: "Auth0",
    slug: "auth0",
    issuer: "",
    issuerPlaceholder: "https://<your-tenant>.auth0.com/",
    hint: "Create a Regular Web Application in Auth0. The issuer is your tenant domain with a trailing slash.",
  },
  {
    id: "keycloak",
    name: "Keycloak",
    slug: "keycloak",
    issuer: "",
    issuerPlaceholder: "https://<host>/realms/<realm>",
    hint: "Create an OpenID Connect client with client authentication on, in the realm your users live in.",
    accountURL: (issuer) => (issuer ? `${trimSlash(issuer)}/account` : ""),
  },
  {
    id: "authentik",
    name: "Authentik",
    slug: "authentik",
    issuer: "",
    issuerPlaceholder: "https://<host>/application/o/<app-slug>/",
    hint: "Create an OAuth2/OpenID provider and an application for it. The issuer ends with the application slug and a trailing slash.",
    accountURL: (issuer) => (origin(issuer) ? `${origin(issuer)}/if/user/` : ""),
  },
  {
    id: "zitadel",
    name: "Zitadel",
    slug: "zitadel",
    issuer: "",
    issuerPlaceholder: "https://<instance>.zitadel.cloud",
    hint: "Create a web application with the Code grant in your Zitadel project. The issuer is your instance domain.",
    accountURL: (issuer) => (issuer ? `${trimSlash(issuer)}/ui/console/users/me?id=general` : ""),
  },
  {
    id: "gitlab",
    name: "GitLab",
    slug: "gitlab",
    issuer: "https://gitlab.com",
    issuerPlaceholder: "https://gitlab.com",
    hint: "Create an application with the openid, email and profile scopes. For self-managed GitLab, use your instance URL.",
    accountURL: (issuer) => (issuer ? `${trimSlash(issuer)}/-/user_settings/profile` : ""),
  },
  {
    id: "custom",
    name: "Custom OIDC provider",
    slug: "",
    issuer: "",
    issuerPlaceholder: "https://auth.example.com",
    hint: "Any provider that publishes /.well-known/openid-configuration at its issuer URL.",
  },
];
