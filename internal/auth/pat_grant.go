package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/google/uuid"
)

// PATCategory is a group of API routes a Personal Access Token can be granted.
type PATCategory string

const (
	PATTasks           PATCategory = "tasks"
	PATPages           PATCategory = "pages"
	PATCycles          PATCategory = "cycles"
	PATModules         PATCategory = "modules"
	PATViews           PATCategory = "views"
	PATProjectSettings PATCategory = "project_settings"
	PATProjects        PATCategory = "projects"
	PATWorkspaces      PATCategory = "workspaces"
	PATUploads         PATCategory = "uploads"
	PATNotifications   PATCategory = "notifications"
	PATProfile         PATCategory = "profile"
)

// PATCategories lists every category in display order.
var PATCategories = []PATCategory{
	PATTasks, PATPages, PATCycles, PATModules, PATViews, PATProjectSettings,
	PATProjects, PATWorkspaces, PATUploads, PATNotifications, PATProfile,
}

// PATProjectCategories are set per project on a selected-projects token; the rest stay token-wide.
var PATProjectCategories = []PATCategory{
	PATTasks, PATPages, PATCycles, PATModules, PATViews, PATProjectSettings,
}

// PATTokenCategories stay token-wide even on a selected-projects token.
var PATTokenCategories = []PATCategory{PATProjects, PATWorkspaces, PATUploads, PATNotifications, PATProfile}

// IsPATProjectCategory reports whether cat is set per project on a selected-projects token.
func IsPATProjectCategory(cat PATCategory) bool {
	return slices.Contains(PATProjectCategories, cat)
}

// PATLevel is the access a token has to a category; Write includes Read.
type PATLevel int

const (
	PATNone PATLevel = iota
	PATRead
	PATWrite
)

func (l PATLevel) String() string {
	switch l {
	case PATRead:
		return "read"
	case PATWrite:
		return "write"
	}
	return "none"
}

func parsePATLevel(s string) (PATLevel, bool) {
	switch s {
	case "none":
		return PATNone, true
	case "read":
		return PATRead, true
	case "write":
		return PATWrite, true
	}
	return PATNone, false
}

const (
	PATProjectAccessAll      = "all"
	PATProjectAccessSelected = "selected"
)

// PATPermissions maps each category to its level; a missing category means none.
type PATPermissions map[PATCategory]PATLevel

// ParsePATPermissions validates a {"category": "none|read|write"} object.
func ParsePATPermissions(raw map[string]string) (PATPermissions, error) {
	perms := PATPermissions{}
	for key, value := range raw {
		cat := PATCategory(key)
		if !slices.Contains(PATCategories, cat) {
			return nil, fmt.Errorf("unknown permission %q", key)
		}
		level, ok := parsePATLevel(value)
		if !ok {
			return nil, fmt.Errorf("permission %q must be none, read or write", key)
		}
		perms[cat] = level
	}
	return perms, nil
}

// Strings returns every category with its level, for JSON responses and storage.
func (p PATPermissions) Strings() map[string]string {
	return p.stringsOf(PATCategories)
}

// ProjectStrings returns only the per-project categories with their levels.
func (p PATPermissions) ProjectStrings() map[string]string {
	return p.stringsOf(PATProjectCategories)
}

func (p PATPermissions) stringsOf(cats []PATCategory) map[string]string {
	out := make(map[string]string, len(cats))
	for _, cat := range cats {
		out[string(cat)] = p[cat].String()
	}
	return out
}

// Any reports whether any of cats is above none.
func (p PATPermissions) Any(cats []PATCategory) bool {
	return slices.ContainsFunc(cats, func(cat PATCategory) bool { return p[cat] > PATNone })
}

// Only returns a copy holding just cats.
func (p PATPermissions) Only(cats []PATCategory) PATPermissions {
	out := PATPermissions{}
	for _, cat := range cats {
		if p[cat] > PATNone {
			out[cat] = p[cat]
		}
	}
	return out
}

// MarshalPATProjectPermissions encodes a project's permissions for personal_access_token_projects.permissions.
func MarshalPATProjectPermissions(p PATPermissions) ([]byte, error) {
	return json.Marshal(p.ProjectStrings())
}

// UnmarshalPATProjectPermissions decodes {"<project id>": {"tasks": "write", ...}}, keeping only per-project categories.
func UnmarshalPATProjectPermissions(data []byte) map[uuid.UUID]PATPermissions {
	var raw map[string]json.RawMessage
	out := map[uuid.UUID]PATPermissions{}
	if json.Unmarshal(data, &raw) != nil {
		return out
	}
	for key, value := range raw {
		if id, err := uuid.Parse(key); err == nil {
			out[id] = UnmarshalPATPermissions(value).Only(PATProjectCategories)
		}
	}
	return out
}

// MarshalPATPermissions encodes permissions for the personal_access_tokens.permissions column.
func MarshalPATPermissions(p PATPermissions) ([]byte, error) {
	return json.Marshal(p.Strings())
}

// UnmarshalPATPermissions decodes the stored column, dropping anything unrecognized.
func UnmarshalPATPermissions(data []byte) PATPermissions {
	var raw map[string]string
	perms := PATPermissions{}
	if json.Unmarshal(data, &raw) != nil {
		return perms
	}
	for key, value := range raw {
		if level, ok := parsePATLevel(value); ok && slices.Contains(PATCategories, PATCategory(key)) {
			perms[PATCategory(key)] = level
		}
	}
	return perms
}

// PATGrant is what an authenticated Personal Access Token may reach, capped later by the user's role.
// A selected-projects grant takes per-project categories from Projects and the rest from Permissions.
type PATGrant struct {
	Permissions PATPermissions
	AllProjects bool
	Projects    map[uuid.UUID]PATPermissions
}

// Allows reports whether the grant has at least level on cat in some project it reaches.
func (g *PATGrant) Allows(cat PATCategory, level PATLevel) bool {
	if g.AllProjects || !IsPATProjectCategory(cat) {
		return g.Permissions[cat] >= level
	}
	for _, perms := range g.Projects {
		if perms[cat] >= level {
			return true
		}
	}
	return false
}

// AllowsProject reports whether the grant reaches the project.
func (g *PATGrant) AllowsProject(id uuid.UUID) bool {
	if g.AllProjects {
		return true
	}
	_, ok := g.Projects[id]
	return ok
}

// AllowsInProject reports whether the grant has at least level on cat within the project.
func (g *PATGrant) AllowsInProject(cat PATCategory, level PATLevel, id uuid.UUID) bool {
	if g.AllProjects {
		return g.Permissions[cat] >= level
	}
	perms, ok := g.Projects[id]
	if !ok {
		return false
	}
	if IsPATProjectCategory(cat) {
		return perms[cat] >= level
	}
	return g.Permissions[cat] >= level
}

// AllowedProjectIDs returns nil when every project is allowed, else the (possibly empty) allowlist.
func (g *PATGrant) AllowedProjectIDs() []uuid.UUID {
	if g.AllProjects {
		return nil
	}
	return g.projectsWhere(func(PATPermissions) bool { return true })
}

// AllowedProjectIDsFor is AllowedProjectIDs narrowed to projects where the grant can read cat.
func (g *PATGrant) AllowedProjectIDsFor(cat PATCategory) []uuid.UUID {
	if g.AllProjects {
		return nil
	}
	return g.projectsWhere(func(p PATPermissions) bool { return !IsPATProjectCategory(cat) || p[cat] >= PATRead })
}

func (g *PATGrant) projectsWhere(keep func(PATPermissions) bool) []uuid.UUID {
	ids := []uuid.UUID{}
	for id, perms := range g.Projects {
		if keep(perms) {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	return ids
}

type patGrantKey struct{}

// WithPATGrant attaches a grant to ctx; in-process tool calls inherit it from the caller.
func WithPATGrant(ctx context.Context, g *PATGrant) context.Context {
	return context.WithValue(ctx, patGrantKey{}, g)
}

// PATGrantFromContext returns the grant of the PAT behind this request, if any.
func PATGrantFromContext(ctx context.Context) (*PATGrant, bool) {
	g, ok := ctx.Value(patGrantKey{}).(*PATGrant)
	return g, ok && g != nil
}

// AllowedProjectIDs returns the project allowlist for queries: nil means no limit.
func AllowedProjectIDs(ctx context.Context) []uuid.UUID {
	if g, ok := PATGrantFromContext(ctx); ok {
		return g.AllowedProjectIDs()
	}
	return nil
}

// AllowedProjectIDsFor returns the allowlist of projects whose cat the request may read: nil means no limit.
func AllowedProjectIDsFor(ctx context.Context, cat PATCategory) []uuid.UUID {
	if g, ok := PATGrantFromContext(ctx); ok {
		return g.AllowedProjectIDsFor(cat)
	}
	return nil
}
