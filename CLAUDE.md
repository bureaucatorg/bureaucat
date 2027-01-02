# Bureaucat - Project Guide for Claude

## Critical Rules

1. **No build/codegen command execution** - Never execute `bun`, `go`, or `sqlc` commands. Always ask the user to run these commands manually.
2. **Static site only** - Nuxt is configured for static site generation (SSR disabled). All data is hydrated via APIs from the Go Echo server. Do not create server-side rendered pages.
3. **API prefix** - All Go API routes must start with `/api/v1/`
4. **Admin routes** - Admin endpoints use `/api/v1/admin/*` in Go and `/admin/*` in Nuxt
5. **UI framework** - Always use shadcn-vue components with Tailwind CSS v4. Write all frontend code in TypeScript.

## Project Overview

Bureaucat is a full-stack approval workflow application with:
- **Backend:** Go 1.25.6 with Echo v5 framework
- **Frontend:** Nuxt 4.3.0 (Vue 3.5) with TypeScript
- **Database:** PostgreSQL 18.1 with sqlc for type-safe queries
- **Styling:** Tailwind CSS v4 + shadcn-vue (new-york style)
- **Package Manager:** Bun (frontend only)
- **Deployment:** Single binary with embedded frontend assets

## Directory Structure

```
bureaucat/
├── cmd/bureaucat/           # Application entry point
│   ├── main.go              # CLI entry, embedded assets
│   ├── embed.go             # Go embed directives
│   ├── dist/                # Production frontend (embedded)
│   └── migrations/          # Production migrations (embedded)
│
├── internal/                # Core application code
│   ├── cli/                 # CLI commands (serve, migrate)
│   ├── server/              # HTTP server, routes, proxy/static
│   ├── handlers/            # HTTP handlers (auth.go, admin.go)
│   ├── auth/                # JWT, password, middleware
│   ├── canvas/              # Live canvas pages (Inkspace sync server, locks, storage)
│   ├── store/               # sqlc-generated database layer
│   └── database/            # Migration management
│
├── landing/                 # Marketing site (Vite + Vue, own nginx image; APP_URL env)
│
├── migrations/              # SQL migration files (####_name.up/down.sql)
├── queries/                 # sqlc query definitions (*.sql)
│
├── web/                     # Nuxt frontend
│   ├── app/
│   │   ├── pages/           # File-based routing
│   │   ├── components/      # Vue components
│   │   │   └── ui/          # shadcn-vue components
│   │   ├── composables/     # useAuth.ts, useAdmin.ts
│   │   ├── middleware/      # auth.ts, guest.ts, admin.ts
│   │   ├── plugins/         # auth.client.ts
│   │   ├── utils/           # validators.ts
│   │   └── lib/             # utils.ts (cn helper)
│   ├── nuxt.config.ts
│   └── components.json      # shadcn-nuxt config
│
├── Dockerfile               # Production multi-stage build
├── docker-compose.yml       # Development environment
├── docker-compose.prod.yml  # Production environment
├── sqlc.yaml                # sqlc configuration
└── .air.toml                # Hot reload configuration
```

## API Routes

### Public Routes
```
POST /api/v1/signup           # User registration
POST /api/v1/signin           # User login
POST /api/v1/token_refresh    # Refresh access token
POST /api/v1/logout           # Logout (revoke tokens)
GET  /api/v1/health           # Health check
GET  /api/v1/ht/              # Detailed health check
```

### SSO Routes (public)
```
GET /api/v1/settings/sso                     # Enabled providers: slug, name, brand, account_url
GET /api/v1/auth/sso/:provider               # Start OIDC flow (provider = slug)
GET /api/v1/auth/sso/:provider/callback      # Callback
GET|PUT /api/v1/admin/settings/sso           # Provider list (secrets masked, kept by slug on PUT)
```
`internal/handlers/sso_settings.go`: any number of OIDC providers (Google is just issuer `https://accounts.google.com`), all via discovery. The slug is immutable: it's in the callback URL and in `users.auth_provider`. The legacy `{google, zitadel}` setting converts on read, keeping those slugs.

### Protected Routes (requires Bearer token)
```
GET  /api/v1/me               # Get current user
```

### Search Routes (requires Bearer token)
```
GET /api/v1/search                 # Command palette: up to 8 tasks, pages, cycles, projects
GET /api/v1/search/advanced        # q + type=tasks|pages, paginated (assistant/MCP/CLI `search` tool)
GET|PUT /api/v1/admin/settings/search  # typo_threshold (0.1-0.9, default 0.5)
```
`internal/store/search.go` + `search_query.go`: generated `search_vector` columns (english, HTML stripped by `bureaucat_search_text`) on tasks/comments/pages, pg_trgm `%>` word similarity on titles and upload filenames, threshold applied per read-only tx via `set_config`. Inline operators (`project:`, `state:`, `assignee:me`, `-label:bug`, `created:>DATE`, ...) compile to SQL; task-only operators return no pages. The board's `search contains` predicate uses the same match and returns `search_match` snippets. Snippets and title highlights are `[{text, match}]` parts, never HTML; `fuzzy` marks title hits that matched by spelling only.

### Assistant Routes (requires Bearer token, PATs rejected)
```
GET    /api/v1/assistant/status                              # Enabled + pinned model
GET    /api/v1/assistant/conversations                       # List own conversations
POST   /api/v1/assistant/conversations                       # Create conversation
GET    /api/v1/assistant/conversations/:id                   # Messages
GET    /api/v1/assistant/conversations/:id/tool-calls/:callId/output # Full tool output
PATCH  /api/v1/assistant/conversations/:id                   # Rename conversation
DELETE /api/v1/assistant/conversations/:id                   # Delete conversation
POST   /api/v1/assistant/conversations/:id/messages          # Send message (SSE)
```
The agent core lives in `internal/assistant` (channel-agnostic). Tools in `tools.go` map 1:1 to API routes and run in-process through the Echo router as the requesting user. Writes run immediately, with no approval step; `Confirm` in the catalog only feeds the MCP `destructiveHint`.
`internal/mattermostbot` is the Mattermost adapter: the notification bot listens over WebSocket, maps the sender's email to a Bureaucat user, and keys conversations by thread root + user. Outside DMs it only answers posts that @mention it, and passes up to 10 unseen top-level channel posts (or, in a thread, posts since the user's previous turn) as `Meta.Chat`, deduped by post ID. The `read_chat_history` local tool lets the agent read further back; a conversation holds at most 100 chat messages.
Files: posts' `metadata.files` ride along as `ChatFile`s (in `Meta.Chat` messages, or `Meta.Files` for the user's own post), metadata only. The `fetch_chat_file` local tool downloads one shown file on request into an upload owned by the asker (`MAX_UPLOAD_SIZE` cap, reused per conversation), which attach tools then accept. The core `read_file` tool (web chat too) reads a conversation upload only when asked: text is inlined (50k runes), images/PDFs are re-sent from storage as native provider blocks (`internal/assistant/files.go`), stripped with a note if the model rejects them.
`read_attachment` (`internal/assistant/attachments.go`) reads a file on a task or comment in the assistant, Mattermost bot, MCP and CLI. It isn't in the catalog because it spans two routes: it finds the file through the project's attachment list route, so project access applies, and a PAT needs Tasks and Uploads read. MCP returns images as image content (5 MB) and PDFs as an embedded resource (10 MB); the CLI saves any file type to disk and never overwrites.

### MCP Route (PAT only)
```
ANY /mcp    # MCP server, stateless Streamable HTTP (exception to the /api/v1 prefix rule)
```
`internal/mcpserver` builds its tools from `assistant.Catalog()`, so new catalog tools appear automatically. Tools taking `upload_id` are excluded, a PAT only sees tools its grant covers (and calls carry the grant into the in-process router), GETs are annotated `readOnlyHint` and `Confirm` tools `destructiveHint`. Calls run via `Service.RunTool` and are logged with via `mcp`.
The `bureaucat api <tool>` CLI (`internal/cli/api.go`) is also generated from the catalog and sends `Tool.BuildRequest` over HTTP with the saved PAT. `internal/server/catalog_drift_test.go` fails when an `/api/v1` route has no catalog tool and isn't listed in `nonCatalogRoutes`.

### Personal Access Tokens (fine-grained)
```
GET|POST       /api/v1/me/tokens            # List (+ max_lifetime_days) / create; PATs rejected
PATCH|DELETE   /api/v1/me/tokens/:tokenId   # Replace grant (permissions, project_access, project_ids, project_permissions) / delete
GET|PUT        /api/v1/admin/settings/pat   # max_lifetime_days (null = no limit); lowering shortens existing tokens
```
A grant is none/read/write per category (`internal/auth/pat_grant.go`) plus all or selected projects. With selected projects, Tasks/Pages/Cycles/Modules/Views/Project settings are set per project (`personal_access_token_projects.permissions`) and the other five stay token-wide; `ProjectMiddleware` checks `AllowsRouteInProject`, task moves need Tasks write on both ends, and cross-project lists filter by the matching category via `AllowedProjectIDsFor`. `internal/auth/pat_routes.go` maps every route to its category; `EnforcePATPermissions` refuses unmapped routes, and `pat_routes_drift_test.go` fails when a route is neither mapped nor in `patDeniedRoutes`. The grant rides in the request context: `ProjectMiddleware` 404s other projects, and cross-project queries take `allowed_project_ids` (nil = no limit). Expiry is required at creation (null only while no admin max) and can't be edited; effective access is still capped by the user's role.

### Workspace Routes
```
GET|POST       /api/v1/workspaces                               # List (own, with caller's role) / create (global admin)
GET|PATCH|DELETE /api/v1/workspaces/:key                        # Get / edit (workspace admin) / delete empty workspace (global admin)
GET|POST       /api/v1/workspaces/:key/members                  # List (admins first; search, page/per_page, X-Total-Count) / add with role member|admin (workspace admin)
PATCH|DELETE   /api/v1/workspaces/:key/members/:userId          # Change role / remove, also from its projects (workspace admin)
GET            /api/v1/workspaces/:key/members/:userId/projects # Project memberships a removal would delete
PATCH          /api/v1/projects/:key/workspace                  # Move project (global admin), missing_members=add|drop
```
Workspace membership is the access boundary. The `project_access` view (migration 0057) is the one definition of who can open a project: workspace admins are project admins, other workspace members keep their project role or are guests (read-only) on projects that aren't `is_private`. `ProjectMiddleware` (`GetEffectiveProjectRole`) and every cross-project list/search/dashboard read it; `project_members` stays for explicit membership (member lists, assignees, leads). Projects created before 0057 start private; new ones default to open. Project members are always workspace members: project member search/add only take workspace members, removal from a workspace deletes its project memberships, project creators are added to the workspace. Only workspace admins (and global admins) create projects. No default workspace; URLs stay flat and the switcher follows the open project or workspace. Pages: `/workspaces` (paginated directory, every user sees their own) and `/workspaces/:key` (Projects, Members, Settings tabs).

### Canvas Pages (project-scoped)
```
GET              /api/v1/projects/:key/pages/:num/canvas/sync                    # WebSocket (access_token cookie, PATs rejected)
GET              /api/v1/projects/:key/pages/:num/canvas                         # What is on it, as text|json|markdown|mermaid
POST             /api/v1/projects/:key/pages/:num/canvas/ops | /canvas/mermaid   # Apply Inkspace ops / import a flowchart (member)
GET|POST         /api/v1/projects/:key/pages/:num/comments                       # Threads / start one (member)
PATCH|DELETE     /api/v1/projects/:key/pages/:num/comments/:threadId             # resolved, anchor (member) / delete own thread, or any as project admin
POST             /api/v1/projects/:key/pages/:num/comments/:threadId/messages    # Reply (member)
PATCH|DELETE     /api/v1/projects/:key/pages/:num/comments/:threadId/messages/:messageId  # Edit own / delete own, or any as project admin
```
`pages.kind` is `document` or `canvas`, fixed at creation; a canvas's `content` is a read-only copy of its text for search, refreshed by `Service.index` within a minute of an edit. The board is [Inkspace](https://www.inkspace.fun) (`@inkspace/vue`, `web/app/components/canvas/CanvasBoard.vue`) synced by its Go package in `internal/canvas`. Keep the npm packages, `inkspace/go` and `inkspace/go/engine` on the same version. Boards are Yjs updates in `canvas_updates`; `internal/canvas/edit.go` reads and edits them through the engine module (Inkspace's own model, run in goja). Reads need no lock; edits (tools `edit_canvas`, `import_canvas_mermaid`) take it like a browser does and show live. Comment and `createPage` ops are refused (`editRules`); the `edit_canvas` guide and schema come from the engine (`OpsGuide`, `OpsSchema`), so they follow its version. The sync `docId` is always `sync`, so anything Inkspace keys by it (`rememberView`) needs its own per-page key. Icons on link cards are off unless `CANVAS_LINK_ICONS` is `true` or an iconaut URL (`internal/server/link_icons.go`, read by browsers from `GET /api/v1/settings/canvas`), because they send link domains to that service. One instance has a canvas open at a time: a session takes a `canvas_locks` lease (30s, renewed every 10s) with a never-reused token, every write checks it in its transaction, and other instances answer 503 so browsers retry. Access is rechecked every minute (`GetCanvasAccess`), and changes disconnect the board so browsers reconnect with the new role.
Comments never live in the board, which any editor can write: the `comments` adapter (`useCanvasComments.ts`) stores them in `canvas_threads`/`canvas_messages`, with the author from the session and `via` for assistant/MCP/PAT. Other viewers refetch on a presence signal, plus a 15s poll. No notifications.

### Workflow Routes (project-scoped)
```
GET    /api/v1/projects/:key/workflow          # Graph config + enabled (any project role)
PUT    /api/v1/projects/:key/workflow          # Replace graph atomically (project admin)
PUT    /api/v1/projects/:key/workflow/enabled  # Toggle enforcement, config kept (project admin)
```
Opt-in per project. Enforced in `internal/workflow` from `CreateTask` (entry states), `UpdateTask` (edges are an allowlist, optional movers: users/assignees/creator) and on-enter assignee actions (also on cross-project move-in). Admins are not exempt. A transition with `from_any` (NULL `from_state_id`) lets tasks enter its target from every state, later-added ones included; an edge between two named states overrides it for that pair, and it can't be automatic (`transitionsFrom` mirrors this in the UI).
Moves (`moveTaskTx`): only the task's creator or a project admin can move it out (same rule as delete). A move into a workflow-enabled project lands in its entry state (default if entry, else first by position) and is refused if it has none, then follows that state's automatic transition if satisfied (the move counts as a visit). Every moved task, subtasks included, logs `task_moved`.
Automatic transitions (`is_auto` + `required_state_ids`) can't be made by hand: after a manual state change in `UpdateTask`, `workflow.AutoAdvance` moves the task on once its activity log shows every required state (one hop, at most one per state). Saving the workflow or enabling it re-checks tasks already parked in an auto edge's source state, without notifications.

### Subtask Routes (project-scoped)
```
GET|POST /api/v1/projects/:key/tasks/:num/subtasks             # Children / attach existing (member) {task_ids}
GET      /api/v1/projects/:key/tasks/:num/subtasks/candidates  # Attachable tasks, own project first
DELETE   /api/v1/projects/:key/tasks/:num/subtasks/:taskId     # Detach (member)
```
One level deep. New subtasks are created in the parent's project (`parent_task_number` on `POST /tasks`); existing ones can come from any project of the workspace the caller can open (any role there). A subtask whose parent is in another project stays on its own project's list, board and stats, isn't deleted or moved with the parent (deleting detaches it), and can be moved on its own. Links that would span workspaces are detached. Children in projects the viewer can't open are only counted (`X-Hidden-Count` header); a parent they can't open is reported as `parent_hidden`.

### Blocker Routes (project-scoped)
```
GET|POST /api/v1/projects/:key/tasks/:num/blockers             # Both directions / link (member) {task_ids, relation}
GET      /api/v1/projects/:key/tasks/:num/blockers/candidates  # Linkable tasks, own project first
DELETE   /api/v1/projects/:key/tasks/:num/blockers/:taskId     # Unlink (member)
```
Links may cross projects within one workspace; the caller must be able to open the other task's project (any role). Linked tasks in projects the viewer can't open are only counted (`blocked_by_hidden`, `blocking_hidden`), and `redactHiddenBlockers` hides them in activity on read. Links survive task moves within the workspace; ones that would span workspaces are dropped when a task or project moves. Informational only, no cycles.

### Template Routes (project-scoped)
```
GET|POST         /api/v1/projects/:key/templates              # List (any role) / create (project admin)
PATCH|DELETE     /api/v1/projects/:key/templates/:templateId  # Update / delete (project admin)
```
Templates carry typed `fields` (text, textarea, number, select, user) plus default priority/labels/assignees. A `user` field's `options` are user IDs of project members; picks render as @mentions (so they follow and get notified), and `limitUserFields` stops offering anyone who left or was deactivated. `CreateTask` takes `template_id` + `fields`; `applyTemplate` in `internal/handlers/templates.go` validates them on every path (UI, assistant, MCP, CLI) and returns what to save on the task: answers live in `tasks.template_*`, apart from the description, which only holds extra details. `template_values` is typed answers by field key (webhooks send them as `task.fields`, with users expanded), `template_html` the rendered answers the UI shows above the description as one text, also used for search and mentions. `PATCH /tasks/:num` takes `fields` as a partial change (`updateTemplateAnswers` in `task_template.go`, null clears) checked against the current template; `template_fields` is the fallback definition once the template is deleted or the task moved project. Picks since removed from a field stay valid on that task, and answers to removed fields go at the next field edit. Tasks made before migration 0065 keep their answers in the description. A field's `show_if` `{field, op, values}` shows it only when an earlier field's answer matches (`template_conditions.go`, mirrored by `web/app/utils/templateConditions.ts`; keep both in step). Fields that depend on a hidden field are hidden too, an unanswered field only matches `empty`, and hidden fields are not required, their values are ignored and they are not saved. With `projects.require_template` on (set via `PATCH /projects/:key`), top-level tasks need a template; subtasks are exempt.

### Shared Field Routes
```
GET|POST         /api/v1/workspaces/:key/shared_fields            # List (any member) / create (workspace admin)
PUT|DELETE       /api/v1/workspaces/:key/shared_fields/:fieldId   # Replace definition / delete (workspace admin)
```
Single template fields shared by a workspace (`internal/handlers/shared_fields.go`). A template field with `shared_field_id` keeps its own `key` and `show_if`; the rest is a copy of the shared definition, so readers of `task_templates.fields` need no lookup. An update rewrites every linked template in one transaction and answers 409 when it would break a template's condition. Anything that saves template fields must go through `prepareTemplateFields` in its transaction, which locks project, shared fields, then templates in that order. Deleting a shared field or moving the project to another workspace leaves normal copies. A shared `user` field lists workspace members; each project only offers those who are its members.

### Git Integration Routes
```
POST             /api/v1/webhooks/git/:connectionId                      # Public forge webhook, checked by HMAC (GitHub/Gitea/Forgejo), GitLab signing token or X-Gitlab-Token
GET|POST         /api/v1/workspaces/:key/git/connections                 # Workspace admin, PATs rejected (secrets are returned)
PATCH|DELETE     /api/v1/workspaces/:key/git/connections/:connectionId
POST             /api/v1/workspaces/:key/git/connections/:connectionId/rotate_secret
GET|PUT          /api/v1/projects/:key/git/settings                      # Project admin: auto_close + close_state_id (completed type) + recent failures
GET              /api/v1/projects/:key/tasks/:num/pull_requests          # Automatic PR links + connected (a connection covers the project; UI hides the section otherwise)
DELETE           /api/v1/projects/:key/tasks/:num/pull_requests/:prId    # Unlink by hand (member); POST .../:prId/restore undoes it
GET|POST|DELETE  /api/v1/projects/:key/tasks/:num/links[/:linkId]        # Manual links (member to edit)
```
Inbound webhooks only (`internal/gitforge` verifies and normalizes payloads; Gitea and Forgejo share the GitHub-like parser). A GitLab connection can hold the `whsec_` signing token GitLab generates (`signing_token` on PATCH, write-only, read back as `has_signing_token`); once set, only deliveries with a valid Standard Webhooks signature within 5 minutes pass and `X-Gitlab-Token` is ignored. A connection is workspace-level (managed in the workspace Settings tab) with a project scope (`all`/`only`/`except`, projects currently in the workspace). `syncPullRequest` in `internal/handlers/git_webhook.go` links a PR to every task whose `KEY-NUM` is in the source branch (any case) or title/description (uppercase); a link drops when its `ref_key` is no longer named, which keeps links of moved tasks. A PR unlinked by hand keeps its `task_pull_requests` row with `unlinked_at` set (applied per PR URL), so webhooks don't relink it while the PR still names the key; it never counts for auto-close, and unlink/restore never run auto-close. Auto-close fires when all linked PRs are merged/closed and one merged; it goes through `workflow.CheckTransition` with no actor (mover-restricted edges block it) and failures land in `git_auto_close_errors` plus an `auto_close_blocked` activity. Git activity has `actor_id` NULL and `via = 'git'` (reads COALESCE it to the nil UUID); only the auto-close state change notifies. Manual links show a known PR's live state but never count for auto-close. Deleting a connection keeps its PRs and links (`connection_id` SET NULL); a connection that later delivers the same PR URL adopts the orphan row.

### Outgoing Webhook Routes
```
GET|POST        /api/v1/workspaces/:key/webhooks                  # Workspace admin, PATs rejected; secret returned only on create/rotate
PATCH|DELETE    /api/v1/workspaces/:key/webhooks/:webhookId       # name, url, events, project_scope/ids, enabled
POST            /api/v1/workspaces/:key/webhooks/:webhookId/rotate_secret | /test
GET             /api/v1/workspaces/:key/webhooks/:webhookId/deliveries  # Last 7 days, paginated; POST .../:deliveryId/redeliver
GET|PUT         /api/v1/admin/settings/webhooks                   # allow_http (default off), allowed_internal_cidrs (default none)
```
`internal/webhooks`: events are `task.created|updated|state_changed|deleted|moved`, `comment.created|updated|deleted`, `blocker.added|removed`, `link.added|removed` and `pull_request.linked|unlinked|state_changed`, signed in the Standard Webhooks format. A blocker event goes out for both tasks and names the other one by ID and key only, since it may be in a project the webhook doesn't cover. PR state changes are merges, closes and reopens, not draft flips. Changes must be saved with `inActivityTx` (or an `activity.Feed` on the caller's transaction), so the change, its activity row and its `webhook_outbox` row commit together. `activityBatch` gives each request a batch ID; a worker folds a batch once it has been quiet for 2s (`fold`: creates absorb their assignees/labels, state changes are separate from `task.updated`), freezes the payload in `webhook_events` and sends from `webhook_deliveries` (7 attempts over ~18h, `webhook-id` = event ID on every attempt). 3 days of unbroken failures disable the webhook. Public https always works; internal IPs need an allowed CIDR, checked on save and again when connecting. A task moved to another workspace sends the old one only its keys. `Server.Shutdown` drains requests (20s), then waits for in-flight deliveries.

### Reaction Routes (project-scoped, any project role, UI-only)
```
GET         /api/v1/projects/:key/tasks/:num/reactions                     # Task + per-comment summaries
POST|DELETE /api/v1/projects/:key/tasks/:num/reactions                     # body {emoji} / ?emoji=
POST|DELETE /api/v1/projects/:key/tasks/:num/comments/:commentId/reactions # same, for a comment
```
`internal/handlers/reactions.go`: `validEmoji` accepts one emoji sequence by Unicode range, at most 20 distinct emojis per target, no activity or notifications, listed in `nonCatalogRoutes`. The picker's emoji data is isolated in `web/app/utils/emojiData.ts` (`unicode-emoji-json`, lazy-loaded). `EmojiPicker.vue` follows WhatsApp Web's layout (icon tabs, one scrolling grid, Recent from localStorage via `useRecentEmojis`).

### Admin Routes (requires Bearer token + admin role)
```
GET    /api/v1/admin/users           # List users (paginated)
POST   /api/v1/admin/users           # Create user
GET    /api/v1/admin/users/:id       # User details (SSO, sessions/tokens, memberships)
PATCH  /api/v1/admin/users/:id       # Edit name, role, email notifications, deactivated (blocks sign-in, sessions, PATs, Mattermost bot)
DELETE /api/v1/admin/users/:id       # Delete user
GET    /api/v1/admin/tokens          # List active refresh tokens
DELETE /api/v1/admin/tokens/:id      # Revoke token
DELETE /api/v1/admin/tokens/expired  # Clean expired tokens
GET    /api/v1/admin/settings/assistant      # LLM provider/model/key (masked)
PUT    /api/v1/admin/settings/assistant      # Update assistant settings
POST   /api/v1/admin/settings/assistant/test # Ping the configured model
GET|PUT /api/v1/admin/settings/update_check  # Toggle hourly releases.bureaucat.org check + What's new (default on)
GET /api/v1/settings/festive_theme + PUT /api/v1/admin/settings/festive_theme  # Christmas theme toggle (public read, default on)
```

## Authentication

- **Access Token:** JWT (HS256), 5 min expiry, sent as `Authorization: Bearer <token>`
- **Refresh Token:** Random 32-byte, SHA-256 hashed in DB, 7-day expiry, httpOnly cookie
- **Token Rotation:** Old refresh token revoked on each refresh
- **Password:** bcrypt with cost 12

## Frontend Patterns

### Adding a New Page
1. Create `web/app/pages/pagename.vue`
2. Use `definePageMeta({ middleware: ['auth'] })` for protected pages
3. Fetch data from API using composables

### Using shadcn Components
```vue
<script setup lang="ts">
import { Button } from '~/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '~/components/ui/card'
</script>
```

### Making API Calls
```typescript
const { getAuthHeader, isAuthenticated } = useAuth()

const response = await fetch('/api/v1/endpoint', {
  method: 'POST',
  headers: {
    'Content-Type': 'application/json',
    ...getAuthHeader()
  },
  credentials: 'include',
  body: JSON.stringify(data)
})
```

## Backend Patterns

### Adding a New Handler
1. Create handler function in `internal/handlers/`
2. Register route in `internal/server/routes.go`
3. Use middleware: `authMiddleware` for protected, add `adminMiddleware` for admin

### Handler Structure
```go
func (h *Handler) MyEndpoint(c echo.Context) error {
    userID := c.Request().Header.Get("X-User-ID")
    // ... handle request
    return c.JSON(http.StatusOK, response)
}
```

### Adding Database Queries
1. Write SQL in `queries/*.sql` with sqlc annotations
2. Ask user to run: `sqlc generate`
3. Use generated methods from `internal/store/`

### Adding Migrations
1. Create `migrations/XXXX_name.up.sql` and `migrations/XXXX_name.down.sql`
2. Ask user to run: `./bureaucat migrate up`

## Development

```bash
# Start development environment (user runs this)
make dev
# or
docker-compose up
```

- Go API: http://localhost:1341
- Nuxt dev server: http://localhost:3041
- Landing dev server: http://localhost:3042 (`/` in the app redirects to `/signin`)
- Hot reload enabled for both

## Production Build

```bash
# Build for production (user runs this)
make build
# or
docker-compose -f docker-compose.prod.yml up --build
```

Produces a single binary with embedded frontend and migrations.

## Environment Variables

Required in `.env`:
```
JWT_SECRET=your-secret-key-minimum-32-chars
DATABASE_URL=postgres://user:pass@host:5432/dbname?sslmode=disable
```

Optional:
```
ACCESS_TOKEN_EXPIRY_MINS=5
REFRESH_TOKEN_EXPIRY_DAYS=7
```

## Key Files Reference

| File | Purpose |
|------|---------|
| `internal/server/routes.go` | All API route registration |
| `internal/handlers/auth.go` | Authentication endpoints |
| `internal/handlers/admin.go` | Admin endpoints |
| `internal/auth/middleware.go` | Auth middleware |
| `web/app/composables/useAuth.ts` | Frontend auth state |
| `web/app/composables/useAdmin.ts` | Admin API calls |
| `queries/auth.sql` | Database query definitions |
| `sqlc.yaml` | sqlc code generation config |
