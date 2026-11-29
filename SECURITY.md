# Security Policy

## Supported Versions

Only the [latest release](https://github.com/bureaucatorg/bureaucat/releases/latest)
receives security fixes. Fixes ship in a new patch release and are not
backported, so please stay on the latest version.

## Reporting a Vulnerability

**Please do not open public issues, discussions or pull requests for security
vulnerabilities.**

Report privately through GitHub's
[private vulnerability reporting](https://github.com/bureaucatorg/bureaucat/security/advisories/new)
(Security tab → "Report a vulnerability"). Only maintainers can see the report.

Please include:

- The affected version (or commit) and how Bureaucat is deployed
- A description of the issue and its impact
- Steps to reproduce or a proof of concept
- Any suggested fix, if you have one

### What to expect

- We aim to acknowledge reports within **3 business days**.
- We will confirm whether the issue is accepted and keep you updated on the fix.
- Once a fix is released, we publish a GitHub Security Advisory (with a CVE
  where applicable) and credit you unless you prefer to stay anonymous.

Please give us reasonable time to release a fix before disclosing publicly.

## Scope

In scope:

- The Bureaucat server, web UI, CLI, MCP server and Mattermost bot in this
  repository
- Official release binaries and container images under `ghcr.io/bureaucatorg`

Out of scope:

- Vulnerabilities in third-party dependencies without a demonstrated impact on
  Bureaucat (report those upstream)
- Issues that require a misconfigured deployment (e.g. a weak `JWT_SECRET`,
  running with `--dev` in production, serving over plain HTTP)
- Denial of service through volumetric traffic, social engineering, or physical
  access
- Findings from automated scanners without a working proof of concept

## Security Model

Bureaucat is self-hosted: each operator is responsible for securing their own
deployment. These are the controls the application provides out of the box.

### Authentication

- Passwords hashed with bcrypt (cost 12)
- Short-lived JWT access tokens (HS256, 5 minutes by default)
- Refresh tokens are random 32-byte values, stored only as SHA-256 hashes, sent
  as `httpOnly`, `Secure`, `SameSite=Strict` cookies, and rotated on every
  refresh
- Personal access tokens are stored hashed and can be scoped read-only
- Single sign-on via Google and Zitadel (OIDC), with optional per-provider
  email domain allowlists
- Admins can deactivate users, which blocks sign-in, sessions, PATs and bot
  access, and can revoke any session

### Authorization

- System roles (admin/user) and per-project roles (guest/member/admin)
- File uploads require an authenticated user
- Assistant write actions require explicit user approval

### Auditability

- Tamper-evident activity log using a SHA-256 hash chain across every action

## Deployment Hardening

- Set a long, random `JWT_SECRET` (at least 32 characters) and keep it out of
  version control
- Serve Bureaucat behind a TLS-terminating reverse proxy (TLS 1.2+)
- Never run `bureaucat serve --dev` in production; it disables secure cookies
- Use TLS for the database connection (`sslmode=require` or stricter) and give
  the database user only the privileges Bureaucat needs
- Integration secrets (SSO, Mattermost, SMTP, LLM keys) are stored in the
  database, so restrict access to the database and its backups
- Verify release binaries against `checksums.txt` before running them
- Subscribe to [releases](https://github.com/bureaucatorg/bureaucat/releases)
  and [security advisories](https://github.com/bureaucatorg/bureaucat/security/advisories)
  to stay updated
