package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"bureaucat/internal/auth"
	"bureaucat/internal/store"
)

// SearchHandler handles global search endpoints.
type SearchHandler struct {
	store  store.Querier
	runner *store.SearchRunner
}

// NewSearchHandler creates a new search handler.
func NewSearchHandler(s store.Querier, runner *store.SearchRunner) *SearchHandler {
	return &SearchHandler{store: s, runner: runner}
}

var searchCategory = map[string]auth.PATCategory{"tasks": auth.PATTasks, "pages": auth.PATPages}

// patAllows reports whether the request's PAT, if any, may read cat.
func patAllows(c *echo.Context, cat auth.PATCategory) bool {
	grant, ok := auth.PATGrantFromContext(c.Request().Context())
	return !ok || grant.Allows(cat, auth.PATRead)
}

// Per-category result cap. Kept small so the palette stays responsive and the
// total payload is bounded regardless of query breadth.
const searchResultLimit = 8

// SearchCycleResult represents a cycle in global search results.
type SearchCycleResult struct {
	ID          uuid.UUID `json:"id"`
	Title       string    `json:"title"`
	StartDate   string    `json:"start_date"`
	EndDate     string    `json:"end_date"`
	ProjectID   uuid.UUID `json:"project_id"`
	ProjectKey  string    `json:"project_key"`
	ProjectName string    `json:"project_name"`
}

// SearchProjectResult represents a project in global search results.
type SearchProjectResult struct {
	ID          uuid.UUID `json:"id"`
	ProjectKey  string    `json:"project_key"`
	Name        string    `json:"name"`
	Description *string   `json:"description,omitempty"`
	IconURL     *string   `json:"icon_url,omitempty"`
}

// SearchResponse bundles results across entity types.
type SearchResponse struct {
	Tasks    []store.TaskSearchHit `json:"tasks"`
	Pages    []store.PageSearchHit `json:"pages"`
	Cycles   []SearchCycleResult   `json:"cycles"`
	Projects []SearchProjectResult `json:"projects"`
}

// AdvancedSearchResponse is one page of task or page results.
type AdvancedSearchResponse struct {
	Type       string                `json:"type"`
	Query      store.SearchQuery     `json:"query"`
	Tasks      []store.TaskSearchHit `json:"tasks"`
	Pages      []store.PageSearchHit `json:"pages"`
	Total      int64                 `json:"total"`
	Page       int                   `json:"page"`
	PerPage    int                   `json:"per_page"`
	TotalPages int                   `json:"total_pages"`
}

func searchError(err error) error {
	var qe *store.SearchQueryError
	if errors.As(err, &qe) {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid search query: "+qe.Error())
	}
	return echo.NewHTTPError(http.StatusInternalServerError, "search failed")
}

// AdvancedSearch runs full-text search with inline operators over tasks (with their
// comments and attachment names) or project pages.
//
//	@Summary		Advanced search
//	@Description	Full-text search over tasks, comments, attachment names and pages. q accepts operators: project:, workspace:, state:, is:, has:, assignee:, creator:, commenter:, label:, priority:, created:, updated:.
//	@Tags			Search
//	@Produce		json
//	@Param			q			query		string	true	"Search text with optional operators"
//	@Param			type		query		string	false	"tasks (default) or pages"
//	@Param			page		query		int		false	"Page number"		default(1)
//	@Param			per_page	query		int		false	"Items per page"	default(20)
//	@Success		200			{object}	AdvancedSearchResponse
//	@Failure		400			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/search/advanced [get]
func (h *SearchHandler) AdvancedSearch(c *echo.Context) error {
	userID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}
	kind := c.QueryParam("type")
	if kind == "" {
		kind = "tasks"
	}
	if kind != "tasks" && kind != "pages" {
		return echo.NewHTTPError(http.StatusBadRequest, "type must be tasks or pages")
	}
	page, _ := strconv.Atoi(c.QueryParam("page"))
	if page < 1 {
		page = 1
	}
	perPage, _ := strconv.Atoi(c.QueryParam("per_page"))
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	if !patAllows(c, searchCategory[kind]) {
		return echo.NewHTTPError(http.StatusForbidden, "token lacks permission "+string(searchCategory[kind])+":read")
	}
	query := store.ParseSearchQuery(c.QueryParam("q"))
	resp := AdvancedSearchResponse{Type: kind, Query: query, Tasks: []store.TaskSearchHit{}, Pages: []store.PageSearchHit{}, Page: page, PerPage: perPage}
	if query.IsEmpty() {
		return c.JSON(http.StatusOK, resp)
	}
	params := store.SearchParams{
		CallerID:   userID,
		IsAdmin:    c.Request().Header.Get(auth.HeaderUserType) == "admin",
		Query:      query,
		Limit:      int32(perPage),
		Offset:     int32((page - 1) * perPage),
		ProjectIDs: auth.AllowedProjectIDsFor(c.Request().Context(), searchCategory[kind]),
	}
	ctx := c.Request().Context()
	if kind == "tasks" {
		resp.Tasks, resp.Total, err = h.runner.SearchTasks(ctx, params)
	} else {
		resp.Pages, resp.Total, err = h.runner.SearchPages(ctx, params)
	}
	if err != nil {
		return searchError(err)
	}
	resp.TotalPages = int((resp.Total + int64(perPage) - 1) / int64(perPage))
	return c.JSON(http.StatusOK, resp)
}

// Search performs a global search across tasks, pages, cycles, and projects the
// authenticated user has access to (or all records, if the user is admin).
//
//	@Summary		Global search
//	@Description	Quick search for the command palette: up to 8 tasks, pages, cycles and projects.
//	@Tags			Search
//	@Produce		json
//	@Param			q	query		string	true	"Search query"
//	@Success		200	{object}	SearchResponse
//	@Failure		401	{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/search [get]
func (h *SearchHandler) Search(c *echo.Context) error {
	userIDStr := c.Request().Header.Get(auth.HeaderUserID)
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}

	parsed := store.ParseSearchQuery(c.QueryParam("q"))
	q := strings.TrimSpace(parsed.Text)
	resp := SearchResponse{Tasks: []store.TaskSearchHit{}, Pages: []store.PageSearchHit{}, Cycles: []SearchCycleResult{}, Projects: []SearchProjectResult{}}
	if parsed.IsEmpty() {
		return c.JSON(http.StatusOK, resp)
	}

	ctx := c.Request().Context()
	isAdmin := c.Request().Header.Get(auth.HeaderUserType) == "admin"
	params := store.SearchParams{CallerID: userID, IsAdmin: isAdmin, Query: parsed, Limit: searchResultLimit}

	if patAllows(c, auth.PATTasks) {
		params.ProjectIDs = auth.AllowedProjectIDsFor(ctx, auth.PATTasks)
		if resp.Tasks, _, err = h.runner.SearchTasks(ctx, params); err != nil {
			return searchError(err)
		}
	}
	if patAllows(c, auth.PATPages) {
		params.ProjectIDs = auth.AllowedProjectIDsFor(ctx, auth.PATPages)
		if resp.Pages, _, err = h.runner.SearchPages(ctx, params); err != nil {
			return searchError(err)
		}
	}
	if q == "" || len(parsed.Operators) > 0 {
		return c.JSON(http.StatusOK, resp)
	}

	// Cycles
	switch {
	case !patAllows(c, auth.PATCycles):
	case isAdmin:
		rows, err := h.store.SearchAllCycles(ctx, store.SearchAllCyclesParams{
			Query:             q,
			LimitCount:        searchResultLimit,
			AllowedProjectIds: auth.AllowedProjectIDsFor(ctx, auth.PATCycles),
		})
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to search cycles")
		}
		resp.Cycles = make([]SearchCycleResult, len(rows))
		for i, r := range rows {
			resp.Cycles[i] = SearchCycleResult{
				ID:          r.ID,
				Title:       r.Title,
				StartDate:   r.StartDate.Time.Format(cycleDateLayout),
				EndDate:     r.EndDate.Time.Format(cycleDateLayout),
				ProjectID:   r.ProjectID,
				ProjectKey:  r.ProjectKey,
				ProjectName: r.ProjectName,
			}
		}
	default:
		rows, err := h.store.SearchUserCycles(ctx, store.SearchUserCyclesParams{
			UserID:            userID,
			Query:             q,
			LimitCount:        searchResultLimit,
			AllowedProjectIds: auth.AllowedProjectIDsFor(ctx, auth.PATCycles),
		})
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to search cycles")
		}
		resp.Cycles = make([]SearchCycleResult, len(rows))
		for i, r := range rows {
			resp.Cycles[i] = SearchCycleResult{
				ID:          r.ID,
				Title:       r.Title,
				StartDate:   r.StartDate.Time.Format(cycleDateLayout),
				EndDate:     r.EndDate.Time.Format(cycleDateLayout),
				ProjectID:   r.ProjectID,
				ProjectKey:  r.ProjectKey,
				ProjectName: r.ProjectName,
			}
		}
	}

	// Projects
	switch {
	case !patAllows(c, auth.PATProjects):
	case isAdmin:
		rows, err := h.store.SearchAllProjects(ctx, store.SearchAllProjectsParams{
			Query:             q,
			LimitCount:        searchResultLimit,
			AllowedProjectIds: auth.AllowedProjectIDs(ctx),
		})
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to search projects")
		}
		resp.Projects = make([]SearchProjectResult, len(rows))
		for i, r := range rows {
			resp.Projects[i] = SearchProjectResult{
				ID:          r.ID,
				ProjectKey:  r.ProjectKey,
				Name:        r.Name,
				Description: textToStringPtr(r.Description),
				IconURL:     pgtypeUUIDToURL(r.IconID),
			}
		}
	default:
		rows, err := h.store.SearchUserProjects(ctx, store.SearchUserProjectsParams{
			UserID:            userID,
			Query:             q,
			LimitCount:        searchResultLimit,
			AllowedProjectIds: auth.AllowedProjectIDs(ctx),
		})
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to search projects")
		}
		resp.Projects = make([]SearchProjectResult, len(rows))
		for i, r := range rows {
			resp.Projects[i] = SearchProjectResult{
				ID:          r.ID,
				ProjectKey:  r.ProjectKey,
				Name:        r.Name,
				Description: textToStringPtr(r.Description),
				IconURL:     pgtypeUUIDToURL(r.IconID),
			}
		}
	}

	return c.JSON(http.StatusOK, resp)
}
