# Scripts

## README screenshots

`readme_screenshots.py` signs in as the demo user, captures each page in light and dark mode, and stitches the pair along the top-right to bottom-left diagonal (light top-left, dark bottom-right).

| File | Page |
|------|------|
| `dashboard.png` | Dashboard with the assistant panel open |
| `task.png` | Task detail with subtasks and blockers (`ENG1-22` by default) |
| `board.png` | Kanban board of that task's project |
| `stats.png` | Stats tab of that task's project |
| `workflow.png` | Workflow editor of that task's project |
| `graph.png` | Task graph of the demo user's tasks in `ENG10` |
| `profile.png` | The demo user's profile |
| `pomodoro.png` | Pomodoro timer |

### 1. Prepare the instance

Run the app locally (`http://localhost:1341`) with `DEMO_MODE=true` so the demo user sees the assistant panel, then load the seed data on a fresh database:

```sh
bureaucat --yes demoreset   # or: bureaucat populatedb
```

Keep the default 100k tasks. The seed is deterministic for a given task count, so `ENG1-22` is the same task on every reset.

Steps 2 and 3 are wrapped in `just generate-screenshots` (flags pass through, e.g. `just generate-screenshots --scale 2`).

### 2. Build the image

```sh
podman build -f scripts/screenshots.Dockerfile -t bureaucat-screenshots scripts
```

Rebuild after editing `readme_screenshots.py`; the script is copied into the image.

### 3. Capture

```sh
podman run --rm --network host --user 0:0 \
  -v "$PWD/docs/screenshots:/out:Z" \
  -e DEMO_USER_EMAIL -e DEMO_USER_PASSWORD \
  bureaucat-screenshots
```

- `--user 0:0` lets rootless Podman write files owned by you. On Docker, use `--user "$(id -u):$(id -g)"` instead.
- `--network host` reaches `localhost:1341`. Drop it when using `--base-url` against a remote instance.
- `:Z` relabels the folder for SELinux and is a no-op elsewhere.

Images land in `docs/screenshots/`, which is gitignored. Host them outside the repo and link them from the main README.

### Options

| Flag | Default | |
|------|---------|---|
| `--task` | `ENG1-22` | Task for the task, board, stats and workflow shots |
| `--base-url` | `http://localhost:1341` | Instance to capture |
| `--width` / `--height` | `1600` / `1000` | Viewport in CSS pixels |
| `--scale` | `3` | Device pixel ratio (output is 4800x3000 by default) |
| `--email` / `--password` | `$DEMO_USER_EMAIL` / `$DEMO_USER_PASSWORD` | Login |

Example: `podman run ... bureaucat-screenshots --scale 2 --task DATA5-10`

### Picking another task

If the seed changes, find a task with subtasks, blockers on both sides, and a workflow in a project where the demo user is admin:

```sql
SELECT p.project_key || '-' || t.task_number AS task
FROM tasks t JOIN projects p ON p.id = t.project_id
WHERE t.deleted_at IS NULL AND t.parent_task_id IS NULL
  AND EXISTS (SELECT 1 FROM tasks c WHERE c.parent_task_id = t.id AND c.deleted_at IS NULL)
  AND EXISTS (SELECT 1 FROM task_blockers b WHERE b.task_id = t.id)
  AND EXISTS (SELECT 1 FROM task_blockers b WHERE b.blocker_task_id = t.id)
  AND EXISTS (SELECT 1 FROM project_workflows w WHERE w.project_id = p.id)
  AND EXISTS (SELECT 1 FROM project_members m JOIN users u ON u.id = m.user_id
              WHERE m.project_id = p.id AND m.role = 'admin' AND u.email = 'demo@example.com')
LIMIT 5;
```

Pass it with `--task`, or update the default in `readme_screenshots.py`.
