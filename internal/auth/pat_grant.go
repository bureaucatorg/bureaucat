package auth

import (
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
	out := make(map[string]string, len(PATCategories))
	for _, cat := range PATCategories {
		out[string(cat)] = p[cat].String()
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
type PATGrant struct {
	Permissions PATPermissions
	AllProjects bool
	ProjectIDs  []uuid.UUID
}

// Allows reports whether the grant has at least level on cat.
func (g *PATGrant) Allows(cat PATCategory, level PATLevel) bool {
	return g.Permissions[cat] >= level
}

// AllowsProject reports whether the grant reaches the project.
func (g *PATGrant) AllowsProject(id uuid.UUID) bool {
	return g.AllProjects || slices.Contains(g.ProjectIDs, id)
}

// AllowedProjectIDs returns nil when every project is allowed, else the (possibly empty) allowlist.
func (g *PATGrant) AllowedProjectIDs() []uuid.UUID {
	if g.AllProjects {
		return nil
	}
	if g.ProjectIDs == nil {
		return []uuid.UUID{}
	}
	return g.ProjectIDs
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
