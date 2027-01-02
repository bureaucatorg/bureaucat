<p align="right">
  <a href="https://zerodha.tech"><img src="https://zerodha.tech/static/images/github-badge.svg" alt="Made at Zerodha Tech" /></a>
</p>

<p align="center">
  <img src="web/public/logo.svg" width="80" alt="BureauCat" />
</p>

<h1 align="center">BureauCat</h1>

<p align="center">
  🔥️📝️⏰ Open-source Jira, Linear, Monday, ClickUp, Plane alternative.
  BureauCat is a modern AI native project management platform that ships as a
  single binary. Run it on a laptop, a server or a fully air-gapped network.
  Kanban boards, approval workflows, a tamper-evident audit log, an AI
  assistant and an MCP server, all free under AGPL-3.0.
</p>

<p align="center">
  <a href="https://github.com/bureaucatorg/bureaucat/releases/latest"><img src="https://img.shields.io/github/v/release/bureaucatorg/bureaucat?sort=semver&color=brightgreen" alt="Latest release" /></a>
  <a href="https://github.com/bureaucatorg/bureaucat/actions/workflows/release.yml"><img src="https://img.shields.io/github/actions/workflow/status/bureaucatorg/bureaucat/release.yml?label=release%20build" alt="Release build" /></a>
  <a href="https://github.com/bureaucatorg/bureaucat/actions/workflows/test.yml"><img src="https://img.shields.io/github/actions/workflow/status/bureaucatorg/bureaucat/test.yml?branch=main&label=tests" alt="Tests" /></a>
  <a href="https://github.com/bureaucatorg/bureaucat/pkgs/container/bureaucat"><img src="https://img.shields.io/badge/ghcr.io-bureaucatorg%2Fbureaucat-blue?logo=docker&logoColor=white" alt="Container image" /></a>
  <a href="https://github.com/bureaucatorg/bureaucat/releases"><img src="https://img.shields.io/github/downloads/bureaucatorg/bureaucat/total" alt="Downloads" /></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/bureaucatorg/bureaucat" alt="Go version" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/bureaucatorg/bureaucat?color=brightgreen" alt="License" /></a>
  <a href="https://github.com/bureaucatorg/bureaucat/commits/main"><img src="https://img.shields.io/github/last-commit/bureaucatorg/bureaucat" alt="Last commit" /></a>
  <a href="https://github.com/bureaucatorg/bureaucat/stargazers"><img src="https://img.shields.io/github/stars/bureaucatorg/bureaucat?style=social" alt="Stars" /></a>
</p>

<p align="center">
  <a href="https://demo.bureaucat.org"><b>Try the demo</b></a> &middot;
  <a href="https://www.bureaucat.org">Website</a> &middot;
  <a href="#install">Install</a> &middot;
  <a href="#quickstart">Quickstart</a> &middot;
  <a href="#features">Features</a> &middot;
  <a href="#screenshots">Screenshots</a>
</p>

<img width="100%" alt="Dashboard with the AI assistant open, in light and dark mode" src="https://github.com/user-attachments/assets/e1b29c5a-edb6-4545-a217-3fcd62141499" />

---

## Why BureauCat

- **One binary.** Server, web app, migrations and CLI in a single file. Add PostgreSQL and an S3-compatible bucket and you're running.
- **Open source, no paid tier.** AGPL-3.0 with no seat limits or license server. Approvals, workflow rules, the audit log and SSO are all included.
- **Runs air-gapped.** No telemetry, optional update checks. Copy it across the gap and point the AI assistant at a local model. See the [air-gapped install guide](https://www.bureaucat.org/air-gapped).

## Features

- **AI assistant** that files and updates tasks as you, with your permissions. Works with Anthropic, OpenAI, OpenRouter, AWS Bedrock or any OpenAI-compatible endpoint (Ollama, vLLM, llama.cpp)
- **MCP server** so Claude Code, Codex and other MCP clients can manage tasks with a personal access token
- **Tamper-evident audit log**: append-only, every entry SHA-256 hash-chained to the previous one, verifiable in one click
- **Projects and tasks** with numbered keys (e.g. `DEVOPS-123`), priorities, labels, assignees, followers, subtasks and blockers
- **Approval workflows**: states such as Approval Pending, allowed transitions, who may move a task, auto-assign on entering a state
- **Templates** with typed, required fields, optionally mandatory per project
- **Kanban boards, cycles, modules, saved views, pages** and a graph view of people and tasks
- **Notifications** batched every 15 minutes: in-app, email digest or Mattermost DM
- **Single sign-on** via any OpenID Connect provider (Google, Zitadel, Authentik, Keycloak, ...), with domain allowlists
- **Role-based access** at system level (admin/user) and project level (guest/member/admin)
- **API tokens, a CLI and a documented REST API** with an OpenAPI spec

## Screenshots

<table>
  <tr>
    <th width="33%">Task detail</th>
    <th width="33%">Workflow editor</th>
    <th width="33%">Project stats</th>
  </tr>
  <tr>
    <td><a href="https://github.com/user-attachments/assets/c9d4571e-d363-4394-8282-7d1d1dc643fb"><img width="100%" alt="Task detail with subtasks and blockers" src="https://github.com/user-attachments/assets/c9d4571e-d363-4394-8282-7d1d1dc643fb" /></a></td>
    <td><a href="https://github.com/user-attachments/assets/2b9586f4-4626-4cdd-811f-9212f2f9f715"><img width="100%" alt="Workflow editor" src="https://github.com/user-attachments/assets/2b9586f4-4626-4cdd-811f-9212f2f9f715" /></a></td>
    <td><a href="https://github.com/user-attachments/assets/8b1b73df-83e6-4b3d-b14e-2877d6f5e211"><img width="100%" alt="Project stats" src="https://github.com/user-attachments/assets/8b1b73df-83e6-4b3d-b14e-2877d6f5e211" /></a></td>
  </tr>
  <tr>
    <th width="33%">Task graph</th>
    <th width="33%">Profile</th>
    <th width="33%">Pomodoro</th>
  </tr>
  <tr>
    <td><a href="https://github.com/user-attachments/assets/a6a3aa08-d34f-477c-8ec9-eff83d87c3ce"><img width="100%" alt="Task graph" src="https://github.com/user-attachments/assets/a6a3aa08-d34f-477c-8ec9-eff83d87c3ce" /></a></td>
    <td><a href="https://github.com/user-attachments/assets/48b7d8a1-9761-4b6e-a9bd-6e9d0c7188d6"><img width="100%" alt="Kanban" src="https://github.com/user-attachments/assets/48b7d8a1-9761-4b6e-a9bd-6e9d0c7188d6" /></a></td>
    <td><a href="https://github.com/user-attachments/assets/c854862e-db0c-4591-af63-40332e49359c"><img width="100%" alt="Pomodoro timer" src="https://github.com/user-attachments/assets/c854862e-db0c-4591-af63-40332e49359c" /></a></td>
  </tr>
</table>

## Tech Stack

| Layer | Technology |
|-------|-----------|
| Backend | Go 1.25 + [Echo v5](https://echo.labstack.com/) |
| Frontend | [Nuxt 4](https://nuxt.com/) (Vue 3.5) + TypeScript |
| Database | PostgreSQL 18 + [sqlc](https://sqlc.dev/) |
| Styling | Tailwind CSS v4 + [shadcn-vue](https://www.shadcn-vue.com/) |
| Package Manager | [Bun](https://bun.sh/) (frontend) |

## Install

Every [release](https://github.com/bureaucatorg/bureaucat/releases) ships a
single binary (frontend and migrations embedded) plus container images. You
also need PostgreSQL and an S3-compatible bucket (e.g. [Garage](https://garagehq.deuxfleurs.fr/)
or [RustFS](https://rustfs.com/)). See the [self-hosting guide](https://www.bureaucat.org/self-hosting)
and the [air-gapped install guide](https://www.bureaucat.org/air-gapped).

### Container image

| Image | Purpose |
|-------|---------|
| [`ghcr.io/bureaucatorg/bureaucat`](https://github.com/bureaucatorg/bureaucat/pkgs/container/bureaucat) | App (API + web UI) on port `1341` |
| [`ghcr.io/bureaucatorg/bureaucat-landing`](https://github.com/bureaucatorg/bureaucat/pkgs/container/bureaucat-landing) | Optional marketing site (nginx), needs `APP_URL` |

Tags: `latest` and each release version (e.g. `v0.16.47`), `linux/amd64` and `linux/arm64`.

```bash
docker pull ghcr.io/bureaucatorg/bureaucat:latest
docker run --env-file .env -p 1341:1341 ghcr.io/bureaucatorg/bureaucat:latest
```

### Binary

Prebuilt archives for `linux` and `darwin` on `amd64` and `arm64`, with a
`checksums.txt` for verification:

```bash
curl -LO https://github.com/bureaucatorg/bureaucat/releases/latest/download/bureaucat_linux_amd64.tar.gz
curl -LO https://github.com/bureaucatorg/bureaucat/releases/latest/download/checksums.txt
sha256sum --ignore-missing -c checksums.txt
tar -xzf bureaucat_linux_amd64.tar.gz
./bureaucat serve --migrate
```

## Quickstart

### Prerequisites

- Docker & Docker Compose

### Development

```bash
# Clone the repo
git clone https://github.com/bureaucatorg/bureaucat.git
cd bureaucat

# Copy environment files
cp .env.example .env

# Start development environment
docker compose up
```

This starts:
- **Go API** at `http://localhost:1341` (with hot reload)
- **Nuxt dev server** at `http://localhost:3041`
- **PostgreSQL** on port 5432
- **pgweb** (DB explorer) at `http://localhost:8081`

### Production

```bash
# Pull published images (set VERSION=v0.16.47 to pin a release)
docker compose -f docker-compose.prod.yml pull
docker compose -f docker-compose.prod.yml up -d

# Or build locally from source
docker compose -f docker-compose.prod.yml up --build
```

Serves everything on port `1341`.

## Configuration

### Environment Variables

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `JWT_SECRET` | Yes | - | Secret key for JWT signing (min 32 chars) |
| `DATABASE_URL` | Yes | - | PostgreSQL connection string |
| `ACCESS_TOKEN_EXPIRY_MINS` | No | `5` | Access token lifetime in minutes |
| `REFRESH_TOKEN_EXPIRY_DAYS` | No | `7` | Refresh token lifetime in days |
| `S3_ENDPOINT` | Yes | - | S3-compatible endpoint for attachments |
| `FILES_BUCKET_NAME` | Yes | - | Bucket name (must already exist) |
| `FILES_BUCKET_ACCESS_KEY_ID` | Yes | - | Bucket access key |
| `FILES_BUCKET_SECRET_ACCESS_KEY` | Yes | - | Bucket secret key |
| `S3_REGION` | No | `garage` | Region used to sign S3 requests (e.g. `us-east-1` for RustFS) |
| `MAX_UPLOAD_SIZE` | No | `10485760` | Max upload size in bytes (10MB) |
| `NOTIFICATION_WINDOW` | No | `15m` | Activity on a task within this window is batched into one notification and email |
| `NOTIFICATION_EMAIL_INTERVAL` | No | `1m` | How often the email digest checks for closed windows |
| `SMTP_CA_FILE` | No | - | PEM bundle trusted for SMTP TLS on top of system CAs (private or self-signed mail servers) |
| `CANVAS_LINK_ICONS` | No | `false` | Site icons on canvas link cards: `true` uses [iconaut.xyz](https://www.iconaut.xyz), or set the base URL of your own iconaut server. Browsers send it the domain of each public link they hover over |

### Integrations

Configure via the **Admin > Integrations** panel:

- **Mattermost** - DM notifications for task assignments and @mentions. Requires a bot token and server URL.
- **AI assistant** - Provider, model and API key. Choose "OpenAI-compatible" with a base URL to use a local model.
- **SSO** - Single sign-on with any number of OpenID Connect providers. Add each provider's issuer URL and client credentials in Admin > Authentication.

## Project Structure

```
bureaucat/
├── cmd/bureaucat/        # Entry point, embedded assets
├── internal/
│   ├── handlers/         # HTTP request handlers
│   ├── server/           # Echo server, routing, middleware
│   ├── auth/             # JWT, password hashing, middleware
│   ├── activity/         # Tamper-proof activity logging
│   ├── notifier/         # Notification system (Mattermost, extensible)
│   ├── store/            # sqlc-generated database layer
│   └── database/         # Migration management
├── migrations/           # SQL migration files
├── queries/              # sqlc query definitions
├── web/                  # Nuxt frontend
│   ├── app/pages/        # File-based routing
│   ├── app/components/   # Vue components + shadcn-vue
│   └── app/composables/  # State management
├── Dockerfile            # Multi-stage production build
└── docker-compose.yml    # Development environment
```

## API

API documentation is available at `/docs` when running the server (Swagger UI).

To regenerate docs:

```bash
swag init -g cmd/bureaucat/main.go -o docs
```

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md)
To report a vulnerability, see [SECURITY.md](SECURITY.md).

## License

[AGPL-3.0](LICENSE)

<a href="https://www.star-history.com/?repos=bureaucatorg%2Fbureaucat&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=bureaucatorg/bureaucat&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=bureaucatorg/bureaucat&type=date&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=bureaucatorg/bureaucat&type=date&legend=top-left" />
 </picture>
</a>
