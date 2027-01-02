package server

import (
	"context"
	"net/http"
	"os"
	"time"

	"github.com/labstack/echo/v5"

	"bureaucat/internal/activity"
	"bureaucat/internal/auth"
	"bureaucat/internal/buildinfo"
	"bureaucat/internal/demo"
)

// HealthResponse represents the health check response
type HealthResponse struct {
	All     bool   `json:"all"`
	DB      bool   `json:"db"`
	API     bool   `json:"api"`
	Version string `json:"version"`
}

// activityBatch groups everything one request logs, so webhooks report it as one change.
func activityBatch(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.SetRequest(c.Request().WithContext(activity.WithBatch(c.Request().Context())))
		return next(c)
	}
}

func (s *Server) registerRoutes() {
	// API routes under /api/v1
	api := s.echo.Group("/api/v1", activityBatch)

	// OpenAPI spec consumed by the /docs page (Scalar)
	api.GET("/openapi.json", openAPISpec)

	api.GET("/health", healthCheck)

	// MCP server, outside /api/v1 by convention; PAT-only (enforced in mcpserver)
	if s.mcpHandler != nil {
		s.echo.Any("/mcp", echo.WrapHandler(s.mcpHandler), auth.Middleware(s.authManager, s.store))
	}
	api.GET("/ht/", s.healthCheckDetailed)

	// Public settings routes
	if s.settingsHandler != nil {
		api.GET("/settings/branding", s.settingsHandler.GetBranding)
		api.GET("/settings/branding/:asset", s.settingsHandler.GetBrandingAsset)
		api.GET("/settings/sso", s.settingsHandler.GetSSOProviders)
		api.GET("/settings/signup", s.settingsHandler.GetSignupSettings)
		api.GET("/settings/festive_theme", s.settingsHandler.GetFestiveTheme)
	}
	api.GET("/settings/demo", demoSettings)

	// Forge webhooks (public; authenticated by the connection's secret)
	if s.taskHandler != nil {
		api.POST("/webhooks/git/:connectionId", s.taskHandler.GitWebhook)
	}

	// SSO auth routes (public)
	if s.oauthHandler != nil {
		api.GET("/auth/sso/:provider", s.oauthHandler.StartSSO)
		api.GET("/auth/sso/:provider/callback", s.oauthHandler.CallbackSSO)
	}

	// Dynamic OG image
	if s.ogHandler != nil {
		api.GET("/og-image", s.ogHandler.OGImage)
	}

	// Auth routes (public)
	if s.authHandler != nil {
		api.POST("/signup", s.authHandler.Signup)
		api.POST("/signin", s.authHandler.Signin)
		api.POST("/token_refresh", s.authHandler.TokenRefresh)
		api.POST("/logout", s.authHandler.Logout)

		if s.uploadHandler != nil {
			api.GET("/uploads/:id", s.uploadHandler.Serve,
				auth.AccessTokenCookieFallback(), auth.Middleware(s.authManager, s.store), auth.EnforcePATPermissions())
		}

		// Browsers can't set headers on a WebSocket, so this one signs in with the cookie.
		if s.pageHandler != nil {
			api.GET("/projects/:projectKey/pages/:pageNum/canvas/sync", s.pageHandler.CanvasSync,
				auth.AccessTokenCookieFallback(), auth.Middleware(s.authManager, s.store), auth.RejectPAT())
		}

		// Protected routes
		protected := api.Group("", auth.Middleware(s.authManager, s.store), auth.EnforcePATPermissions())
		protected.GET("/me", s.authHandler.Me)
		if s.taskHandler != nil {
			protected.GET("/me/tasks", s.taskHandler.MyTasks)
		}

		protected.GET("/settings/canvas", s.canvasSettings)
		if s.settingsHandler != nil {
			protected.GET("/settings/dashboard_message", s.settingsHandler.GetDashboardMessage)
		}

		// Per-user in-app notifications
		if s.notificationsHandler != nil {
			protected.GET("/me/notifications", s.notificationsHandler.ListNotifications)
			protected.GET("/me/notifications/unread_count", s.notificationsHandler.GetUnreadCount)
			protected.POST("/me/notifications/:id/read", s.notificationsHandler.MarkRead)
			protected.POST("/me/notifications/read_all", s.notificationsHandler.MarkAllRead)
			protected.GET("/me/notification_settings", s.notificationsHandler.GetNotificationSettings)
			protected.PUT("/me/notification_settings", s.notificationsHandler.UpdateNotificationSettings)
		}

		if s.releasesHandler != nil {
			protected.GET("/releases", s.releasesHandler.ListReleases)
		}

		// Personal Access Token routes (not accessible via PAT)
		if s.patHandler != nil {
			patGroup := protected.Group("", auth.RejectPAT())
			patGroup.GET("/me/tokens", s.patHandler.ListTokens)
			patGroup.POST("/me/tokens", s.patHandler.CreateToken)
			patGroup.PATCH("/me/tokens/:tokenId", s.patHandler.UpdateToken)
			patGroup.DELETE("/me/tokens/:tokenId", s.patHandler.DeleteToken)
		}

		// LLM assistant (web adapter); PATs are rejected
		if s.assistantHandler != nil {
			assistantGroup := protected.Group("/assistant", auth.RejectPAT())
			assistantGroup.GET("/status", s.assistantHandler.GetStatus)
			assistantGroup.GET("/conversations", s.assistantHandler.ListConversations)
			assistantGroup.POST("/conversations", s.assistantHandler.CreateConversation)
			assistantGroup.GET("/conversations/:id", s.assistantHandler.GetConversation)
			assistantGroup.GET("/conversations/:id/tool-calls/:callId/output", s.assistantHandler.GetToolOutput)
			assistantGroup.PATCH("/conversations/:id", s.assistantHandler.RenameConversation)
			assistantGroup.DELETE("/conversations/:id", s.assistantHandler.DeleteConversation)
			assistantGroup.POST("/conversations/:id/messages", s.assistantHandler.SendMessage)
		}
		// Workspace-level active cycles dashboard (across all projects)
		if s.cycleHandler != nil {
			protected.GET("/cycles/active", s.cycleHandler.ListActiveCycles)
		}
		// Workspace-level active modules dashboard (across all projects)
		if s.moduleHandler != nil {
			protected.GET("/modules/active", s.moduleHandler.ListActiveModules)
		}

		// Global search across tasks, cycles, projects the user can see.
		if s.searchHandler != nil {
			protected.GET("/search", s.searchHandler.Search)
			protected.GET("/search/advanced", s.searchHandler.AdvancedSearch)
		}

		protected.GET("/users/:id", s.authHandler.GetUserProfile)
		protected.GET("/users/:id/activity", s.authHandler.GetUserActivity)
		protected.GET("/users/:id/activity/graph", s.authHandler.GetUserActivityGraph)
		protected.GET("/graph", s.adminHandler.GetMyTaskGraph)
		protected.GET("/graph/filters", s.adminHandler.GetMyTaskGraphFilters)

		// File uploads (authenticated)
		if s.uploadHandler != nil {
			protected.POST("/uploads", s.uploadHandler.Upload)
		}

		// Workspace routes (authenticated). Workspace membership is the access
		// boundary for its projects; create/delete stay with global admins.
		if s.workspaceHandler != nil {
			protected.GET("/workspaces", s.workspaceHandler.ListWorkspaces)
			protected.POST("/workspaces", s.workspaceHandler.CreateWorkspace, auth.AdminMiddleware())

			// Workspace-specific routes (requires workspace membership; admins bypass)
			workspaceGroup := protected.Group("/workspaces/:workspaceKey", auth.WorkspaceMiddleware(s.store))
			wsAdmin := auth.WorkspaceAdminMiddleware()

			workspaceGroup.GET("", s.workspaceHandler.GetWorkspace)
			workspaceGroup.PATCH("", s.workspaceHandler.UpdateWorkspace, wsAdmin)
			workspaceGroup.DELETE("", s.workspaceHandler.DeleteWorkspace, auth.AdminMiddleware())

			// Workspace members
			workspaceGroup.GET("/members", s.workspaceHandler.ListMembers)
			workspaceGroup.GET("/members/search", s.workspaceHandler.SearchUsers, wsAdmin)
			workspaceGroup.POST("/members", s.workspaceHandler.AddMember, wsAdmin)
			workspaceGroup.PATCH("/members/:userId", s.workspaceHandler.UpdateMemberRole, wsAdmin)
			workspaceGroup.GET("/members/:userId/projects", s.workspaceHandler.ListMemberProjects, wsAdmin)
			workspaceGroup.DELETE("/members/:userId", s.workspaceHandler.RemoveMember, wsAdmin)

			// Template fields shared by the workspace's projects
			workspaceGroup.GET("/shared_fields", s.workspaceHandler.ListSharedFields)
			workspaceGroup.POST("/shared_fields", s.workspaceHandler.CreateSharedField, wsAdmin)
			workspaceGroup.PUT("/shared_fields/:fieldId", s.workspaceHandler.UpdateSharedField, wsAdmin)
			workspaceGroup.DELETE("/shared_fields/:fieldId", s.workspaceHandler.DeleteSharedField, wsAdmin)

			// Git connections expose webhook secrets, so PATs are refused.
			if s.taskHandler != nil {
				gitGroup := workspaceGroup.Group("/git/connections", auth.RejectPAT(), wsAdmin)
				gitGroup.GET("", s.taskHandler.ListGitConnections)
				gitGroup.POST("", s.taskHandler.CreateGitConnection)
				gitGroup.PATCH("/:connectionId", s.taskHandler.UpdateGitConnection)
				gitGroup.DELETE("/:connectionId", s.taskHandler.DeleteGitConnection)
				gitGroup.POST("/:connectionId/rotate_secret", s.taskHandler.RotateGitConnectionSecret)
			}

			// Outgoing webhooks send workspace data elsewhere, so PATs are refused.
			if s.webhookHandler != nil {
				webhookGroup := workspaceGroup.Group("/webhooks", auth.RejectPAT(), wsAdmin)
				webhookGroup.GET("", s.webhookHandler.ListWebhooks)
				webhookGroup.POST("", s.webhookHandler.CreateWebhook)
				webhookGroup.PATCH("/:webhookId", s.webhookHandler.UpdateWebhook)
				webhookGroup.DELETE("/:webhookId", s.webhookHandler.DeleteWebhook)
				webhookGroup.POST("/:webhookId/rotate_secret", s.webhookHandler.RotateWebhookSecret)
				webhookGroup.POST("/:webhookId/test", s.webhookHandler.TestWebhook)
				webhookGroup.GET("/:webhookId/deliveries", s.webhookHandler.ListWebhookDeliveries)
				webhookGroup.POST("/:webhookId/deliveries/:deliveryId/redeliver", s.webhookHandler.RedeliverWebhookDelivery)
			}
		}

		// Project routes (authenticated)
		if s.projectHandler != nil {
			protected.GET("/projects", s.projectHandler.ListProjects)
			protected.POST("/projects", s.projectHandler.CreateProject)

			// Reassign a project to another workspace (admin only). Registered
			// outside the project group so it bypasses project membership and the
			// disabled read-only guard. Intended for one-time data migrations.
			protected.GET("/projects/:projectKey/workspace/move-impact", s.projectHandler.GetMoveProjectImpact, auth.AdminMiddleware())
			protected.PATCH("/projects/:projectKey/workspace", s.projectHandler.MoveProjectToWorkspace, auth.AdminMiddleware())

			// Project-specific routes (requires project membership)
			projectGroup := protected.Group("/projects/:projectKey", auth.ProjectMiddleware(s.store))

			// Project CRUD
			projectGroup.GET("", s.projectHandler.GetProject)
			projectGroup.PATCH("", s.projectHandler.UpdateProject, auth.ProjectRoleMiddleware("admin"))
			projectGroup.PATCH("/disabled", s.projectHandler.SetProjectDisabled, auth.ProjectRoleMiddleware("admin"))
			projectGroup.DELETE("", s.projectHandler.DeleteProject, auth.ProjectRoleMiddleware("admin"))
			projectGroup.GET("/stats", s.projectHandler.GetProjectStats)

			// Project members
			projectGroup.GET("/members", s.projectHandler.ListMembers)
			projectGroup.GET("/members/search", s.projectHandler.SearchUsers, auth.ProjectRoleMiddleware("admin"))
			projectGroup.POST("/members", s.projectHandler.AddMember, auth.ProjectRoleMiddleware("admin"))
			projectGroup.PATCH("/members/:userId", s.projectHandler.UpdateMemberRole, auth.ProjectRoleMiddleware("admin"))
			projectGroup.DELETE("/members/:userId", s.projectHandler.RemoveMember, auth.ProjectRoleMiddleware("admin"))

			// Project states
			projectGroup.GET("/states", s.projectHandler.ListStates)
			projectGroup.POST("/states", s.projectHandler.CreateState, auth.ProjectRoleMiddleware("admin"))
			projectGroup.PATCH("/states/:stateId", s.projectHandler.UpdateState, auth.ProjectRoleMiddleware("admin"))
			projectGroup.POST("/states/:stateId/default", s.projectHandler.SetDefaultState, auth.ProjectRoleMiddleware("admin"))
			projectGroup.DELETE("/states/:stateId", s.projectHandler.DeleteState, auth.ProjectRoleMiddleware("admin"))

			// Project labels
			projectGroup.GET("/labels", s.projectHandler.ListLabels)
			projectGroup.POST("/labels", s.projectHandler.CreateLabel, auth.ProjectRoleMiddleware("member"))
			projectGroup.PATCH("/labels/:labelId", s.projectHandler.UpdateLabel, auth.ProjectRoleMiddleware("admin"))
			projectGroup.DELETE("/labels/:labelId", s.projectHandler.DeleteLabel, auth.ProjectRoleMiddleware("admin"))

			// Task templates
			projectGroup.GET("/templates", s.projectHandler.ListTemplates)
			projectGroup.POST("/templates", s.projectHandler.CreateTemplate, auth.ProjectRoleMiddleware("admin"))
			projectGroup.PATCH("/templates/:templateId", s.projectHandler.UpdateTemplate, auth.ProjectRoleMiddleware("admin"))
			projectGroup.DELETE("/templates/:templateId", s.projectHandler.DeleteTemplate, auth.ProjectRoleMiddleware("admin"))

			// Pages (project documentation). Reads open to members; writes gated to members.
			if s.pageHandler != nil {
				projectGroup.GET("/pages", s.pageHandler.ListPages)
				projectGroup.POST("/pages", s.pageHandler.CreatePage, auth.ProjectRoleMiddleware("member"))
				projectGroup.GET("/pages/:pageNum", s.pageHandler.GetPage)
				projectGroup.PATCH("/pages/:pageNum", s.pageHandler.UpdatePage, auth.ProjectRoleMiddleware("member"))
				projectGroup.DELETE("/pages/:pageNum", s.pageHandler.DeletePage, auth.ProjectRoleMiddleware("member"))

				// Canvas contents, for the assistant, MCP and CLI
				projectGroup.GET("/pages/:pageNum/canvas", s.pageHandler.ReadCanvas)
				projectGroup.POST("/pages/:pageNum/canvas/ops", s.pageHandler.EditCanvas, auth.ProjectRoleMiddleware("member"))
				projectGroup.POST("/pages/:pageNum/canvas/mermaid", s.pageHandler.ImportCanvasMermaid, auth.ProjectRoleMiddleware("member"))

				// Canvas comments
				projectGroup.GET("/pages/:pageNum/comments", s.pageHandler.ListCanvasComments)
				projectGroup.POST("/pages/:pageNum/comments", s.pageHandler.CreateCanvasThread, auth.ProjectRoleMiddleware("member"))
				projectGroup.PATCH("/pages/:pageNum/comments/:threadId", s.pageHandler.UpdateCanvasThread, auth.ProjectRoleMiddleware("member"))
				projectGroup.DELETE("/pages/:pageNum/comments/:threadId", s.pageHandler.DeleteCanvasThread, auth.ProjectRoleMiddleware("member"))
				projectGroup.POST("/pages/:pageNum/comments/:threadId/messages", s.pageHandler.ReplyCanvasThread, auth.ProjectRoleMiddleware("member"))
				projectGroup.PATCH("/pages/:pageNum/comments/:threadId/messages/:messageId", s.pageHandler.EditCanvasMessage, auth.ProjectRoleMiddleware("member"))
				projectGroup.DELETE("/pages/:pageNum/comments/:threadId/messages/:messageId", s.pageHandler.DeleteCanvasMessage, auth.ProjectRoleMiddleware("member"))
			}

			// Views (saved filter combinations)
			if s.viewHandler != nil {
				projectGroup.GET("/views", s.viewHandler.ListViews)
				projectGroup.POST("/views", s.viewHandler.CreateView, auth.ProjectRoleMiddleware("member"))
				projectGroup.PATCH("/views/reorder", s.viewHandler.ReorderViews, auth.ProjectRoleMiddleware("member"))
				projectGroup.GET("/views/:slug", s.viewHandler.GetView)
				projectGroup.PATCH("/views/:slug", s.viewHandler.UpdateView, auth.ProjectRoleMiddleware("member"))
				projectGroup.DELETE("/views/:slug", s.viewHandler.DeleteView, auth.ProjectRoleMiddleware("member"))
			}

			// Cycles
			if s.cycleHandler != nil {
				projectGroup.GET("/cycles", s.cycleHandler.ListCycles)
				projectGroup.GET("/cycles/all", s.cycleHandler.ListAllProjectCycles)
				projectGroup.POST("/cycles", s.cycleHandler.CreateCycle, auth.ProjectRoleMiddleware("member"))
				projectGroup.GET("/cycles/unassigned-tasks", s.cycleHandler.ListUnassignedTasks)
				projectGroup.GET("/cycles/:cycleId", s.cycleHandler.GetCycle)
				projectGroup.PATCH("/cycles/:cycleId", s.cycleHandler.UpdateCycle, auth.ProjectRoleMiddleware("member"))
				projectGroup.DELETE("/cycles/:cycleId", s.cycleHandler.DeleteCycle, auth.ProjectRoleMiddleware("member"))
				projectGroup.GET("/cycles/:cycleId/tasks", s.cycleHandler.ListCycleTasks)
				projectGroup.POST("/cycles/:cycleId/tasks", s.cycleHandler.AddCycleTasks, auth.ProjectRoleMiddleware("member"))
				projectGroup.DELETE("/cycles/:cycleId/tasks/:taskId", s.cycleHandler.RemoveCycleTask, auth.ProjectRoleMiddleware("member"))
				projectGroup.GET("/cycles/:cycleId/metrics", s.cycleHandler.GetCycleMetrics)
			}

			// Modules
			if s.moduleHandler != nil {
				projectGroup.GET("/modules", s.moduleHandler.ListModules)
				projectGroup.POST("/modules", s.moduleHandler.CreateModule, auth.ProjectRoleMiddleware("member"))
				projectGroup.GET("/modules/tasks-picker", s.moduleHandler.ListProjectTasksNotInModule)
				projectGroup.GET("/modules/:moduleId", s.moduleHandler.GetModule)
				projectGroup.PATCH("/modules/:moduleId", s.moduleHandler.UpdateModule, auth.ProjectRoleMiddleware("member"))
				projectGroup.DELETE("/modules/:moduleId", s.moduleHandler.DeleteModule, auth.ProjectRoleMiddleware("member"))
				projectGroup.POST("/modules/:moduleId/duplicate", s.moduleHandler.DuplicateModule, auth.ProjectRoleMiddleware("member"))
				projectGroup.GET("/modules/:moduleId/tasks", s.moduleHandler.ListModuleTasks)
				projectGroup.POST("/modules/:moduleId/tasks", s.moduleHandler.AddModuleTasks, auth.ProjectRoleMiddleware("member"))
				projectGroup.DELETE("/modules/:moduleId/tasks/:taskId", s.moduleHandler.RemoveModuleTask, auth.ProjectRoleMiddleware("member"))
				projectGroup.GET("/modules/:moduleId/members", s.moduleHandler.ListModuleMembers)
				projectGroup.POST("/modules/:moduleId/members", s.moduleHandler.AddModuleMember, auth.ProjectRoleMiddleware("member"))
				projectGroup.DELETE("/modules/:moduleId/members/:userId", s.moduleHandler.RemoveModuleMember, auth.ProjectRoleMiddleware("member"))
				projectGroup.GET("/modules/:moduleId/metrics", s.moduleHandler.GetModuleMetrics)
			}

			// Tasks
			if s.taskHandler != nil {
				projectGroup.GET("/tasks", s.taskHandler.ListTasks)
				projectGroup.POST("/tasks", s.taskHandler.CreateTask, auth.ProjectRoleMiddleware("member"))
				projectGroup.POST("/tasks/move", s.taskHandler.MoveTasks, auth.ProjectRoleMiddleware("member"))
				projectGroup.POST("/tasks/delete", s.taskHandler.DeleteTasks, auth.ProjectRoleMiddleware("admin"))
				projectGroup.GET("/tasks/:taskNum", s.taskHandler.GetTask)
				projectGroup.POST("/tasks/:taskNum/move", s.taskHandler.MoveTask, auth.ProjectRoleMiddleware("member"))
				projectGroup.PATCH("/tasks/:taskNum", s.taskHandler.UpdateTask, auth.ProjectRoleMiddleware("member"))
				projectGroup.DELETE("/tasks/:taskNum", s.taskHandler.DeleteTask, auth.ProjectRoleMiddleware("member"))

				// Subtasks (children created via POST /tasks with parent_task_number)
				projectGroup.GET("/tasks/:taskNum/subtasks", s.taskHandler.ListSubtasks)
				// Candidate tasks for attaching an existing task as a subtask.
				projectGroup.GET("/tasks/:taskNum/subtasks/candidates", s.taskHandler.ListSubtaskCandidates)
				// Attach existing tasks as subtasks (re-parenting allowed).
				projectGroup.POST("/tasks/:taskNum/subtasks", s.taskHandler.AttachSubtasks, auth.ProjectRoleMiddleware("member"))
				// Detach a subtask (it becomes a top-level task again).
				projectGroup.DELETE("/tasks/:taskNum/subtasks/:taskId", s.taskHandler.DetachSubtask, auth.ProjectRoleMiddleware("member"))

				// Task blockers (same-workspace links, both directions)
				projectGroup.GET("/tasks/:taskNum/blockers", s.taskHandler.ListTaskBlockers)
				projectGroup.GET("/tasks/:taskNum/blockers/candidates", s.taskHandler.ListBlockerCandidates)
				projectGroup.POST("/tasks/:taskNum/blockers", s.taskHandler.AddTaskBlockers, auth.ProjectRoleMiddleware("member"))
				projectGroup.DELETE("/tasks/:taskNum/blockers/:taskId", s.taskHandler.RemoveTaskBlocker, auth.ProjectRoleMiddleware("member"))

				// Workflow engine (opt-in per project)
				projectGroup.GET("/workflow", s.taskHandler.GetWorkflow)
				projectGroup.PUT("/workflow", s.taskHandler.SaveWorkflow, auth.ProjectRoleMiddleware("admin"))
				projectGroup.PUT("/workflow/enabled", s.taskHandler.SetWorkflowEnabled, auth.ProjectRoleMiddleware("admin"))

				// Git: auto-close settings, linked pull requests and manual links
				projectGroup.GET("/git/settings", s.taskHandler.GetProjectGitSettings, auth.ProjectRoleMiddleware("admin"))
				projectGroup.PUT("/git/settings", s.taskHandler.UpdateProjectGitSettings, auth.ProjectRoleMiddleware("admin"))
				projectGroup.GET("/tasks/:taskNum/pull_requests", s.taskHandler.ListTaskPullRequests)
				projectGroup.DELETE("/tasks/:taskNum/pull_requests/:pullRequestId", s.taskHandler.UnlinkTaskPullRequest, auth.ProjectRoleMiddleware("member"))
				projectGroup.POST("/tasks/:taskNum/pull_requests/:pullRequestId/restore", s.taskHandler.RestoreTaskPullRequest, auth.ProjectRoleMiddleware("member"))
				projectGroup.GET("/tasks/:taskNum/links", s.taskHandler.ListTaskLinks)
				projectGroup.POST("/tasks/:taskNum/links", s.taskHandler.CreateTaskLink, auth.ProjectRoleMiddleware("member"))
				projectGroup.DELETE("/tasks/:taskNum/links/:linkId", s.taskHandler.DeleteTaskLink, auth.ProjectRoleMiddleware("member"))

				// Task assignees
				projectGroup.POST("/tasks/:taskNum/assignees", s.taskHandler.AddAssignee, auth.ProjectRoleMiddleware("member"))
				projectGroup.DELETE("/tasks/:taskNum/assignees/:userId", s.taskHandler.RemoveAssignee, auth.ProjectRoleMiddleware("member"))

				// Task followers (self only; any project role)
				projectGroup.POST("/tasks/:taskNum/follow", s.taskHandler.FollowTask)
				projectGroup.DELETE("/tasks/:taskNum/follow", s.taskHandler.UnfollowTask)

				// Task labels
				projectGroup.POST("/tasks/:taskNum/labels", s.taskHandler.AddLabel, auth.ProjectRoleMiddleware("member"))
				projectGroup.DELETE("/tasks/:taskNum/labels/:labelId", s.taskHandler.RemoveLabel, auth.ProjectRoleMiddleware("member"))
			}

			// Attachments
			if s.attachmentHandler != nil {
				projectGroup.GET("/tasks/:taskNum/attachments", s.attachmentHandler.ListTaskAttachments)
				projectGroup.POST("/tasks/:taskNum/attachments", s.attachmentHandler.AttachToTask, auth.ProjectRoleMiddleware("member"))
				projectGroup.DELETE("/tasks/:taskNum/attachments/:attachmentId", s.attachmentHandler.DeleteTaskAttachment, auth.ProjectRoleMiddleware("member"))

				projectGroup.GET("/tasks/:taskNum/comments/:commentId/attachments", s.attachmentHandler.ListCommentAttachments)
				projectGroup.POST("/tasks/:taskNum/comments/:commentId/attachments", s.attachmentHandler.AttachToComment, auth.ProjectRoleMiddleware("member"))
				projectGroup.DELETE("/tasks/:taskNum/comments/:commentId/attachments/:attachmentId", s.attachmentHandler.DeleteCommentAttachment, auth.ProjectRoleMiddleware("member"))
			}

			// Comments and Activity
			if s.commentHandler != nil {
				projectGroup.GET("/tasks/:taskNum/comments", s.commentHandler.ListComments)
				projectGroup.POST("/tasks/:taskNum/comments", s.commentHandler.CreateComment, auth.ProjectRoleMiddleware("member"))
				projectGroup.PATCH("/tasks/:taskNum/comments/:commentId", s.commentHandler.UpdateComment, auth.ProjectRoleMiddleware("member"))
				projectGroup.DELETE("/tasks/:taskNum/comments/:commentId", s.commentHandler.DeleteComment, auth.ProjectRoleMiddleware("member"))

				// Emoji reactions (any project role; no activity or notifications)
				projectGroup.GET("/tasks/:taskNum/reactions", s.commentHandler.ListReactions)
				projectGroup.POST("/tasks/:taskNum/reactions", s.commentHandler.AddTaskReaction)
				projectGroup.DELETE("/tasks/:taskNum/reactions", s.commentHandler.RemoveTaskReaction)
				projectGroup.POST("/tasks/:taskNum/comments/:commentId/reactions", s.commentHandler.AddCommentReaction)
				projectGroup.DELETE("/tasks/:taskNum/comments/:commentId/reactions", s.commentHandler.RemoveCommentReaction)

				// Activity log
				projectGroup.GET("/tasks/:taskNum/activity", s.commentHandler.GetActivity)
				projectGroup.GET("/tasks/:taskNum/activity/verify", s.commentHandler.VerifyActivity)
			}
		}

		// Admin routes (requires auth + admin)
		admin := api.Group("/admin", auth.Middleware(s.authManager, s.store), auth.RejectPAT(), auth.EnforcePATPermissions(), auth.AdminMiddleware())
		admin.GET("/users", s.adminHandler.ListUsers)
		admin.POST("/users", s.adminHandler.CreateUser)
		admin.DELETE("/users/:id", s.adminHandler.DeleteUser)
		admin.GET("/users/:id", s.adminHandler.GetUserDetail)
		admin.PATCH("/users/:id", s.adminHandler.UpdateUser)
		admin.PUT("/users/:id/role", s.adminHandler.UpdateUserRole)
		admin.PUT("/users/:id/password", s.adminHandler.ResetUserPassword)
		admin.POST("/users/:id/merge", s.adminHandler.MergeUser)
		admin.GET("/tokens", s.adminHandler.ListTokens)
		admin.DELETE("/tokens/:id", s.adminHandler.RevokeToken)
		admin.DELETE("/tokens/expired", s.adminHandler.CleanupExpiredTokens)
		admin.GET("/stats", s.adminHandler.GetStats)
		admin.GET("/graph", s.adminHandler.GetTaskGraph)
		admin.GET("/graph/filters", s.adminHandler.GetTaskGraphFilters)
		admin.GET("/projects/deleted", s.adminHandler.ListDeletedProjects)
		admin.POST("/projects/:id/restore", s.adminHandler.RestoreProject)

		// Admin settings
		if s.settingsHandler != nil {
			admin.PUT("/settings/branding", s.settingsHandler.UpdateBranding)
			admin.PUT("/settings/branding/:asset", s.settingsHandler.UploadBrandingAsset)
			admin.DELETE("/settings/branding/:asset", s.settingsHandler.RemoveBrandingAsset)
			admin.PUT("/settings/signup", s.settingsHandler.UpdateSignupSettings)
			admin.PUT("/settings/festive_theme", s.settingsHandler.UpdateFestiveTheme)
			admin.PUT("/settings/dashboard_message", s.settingsHandler.UpdateDashboardMessage)
			admin.GET("/settings/sso", s.settingsHandler.GetSSOSettings)
			admin.PUT("/settings/sso", s.settingsHandler.UpdateSSOSettings)
			admin.GET("/settings/new_user_defaults", s.settingsHandler.GetNewUserDefaults)
			admin.PUT("/settings/new_user_defaults", s.settingsHandler.UpdateNewUserDefaults)
			admin.GET("/settings/mattermost", s.settingsHandler.GetMattermostSettings)
			admin.PUT("/settings/mattermost", s.settingsHandler.UpdateMattermostSettings)
			admin.POST("/settings/mattermost/test", s.settingsHandler.TestMattermostConnection)
			admin.GET("/settings/smtp", s.settingsHandler.GetSMTPSettings)
			admin.PUT("/settings/smtp", s.settingsHandler.UpdateSMTPSettings)
			admin.POST("/settings/smtp/test", s.settingsHandler.TestSMTPSettings)
			admin.GET("/settings/search", s.settingsHandler.GetSearchSettings)
			admin.PUT("/settings/search", s.settingsHandler.UpdateSearchSettings)
		}

		if s.webhookHandler != nil {
			admin.GET("/settings/webhooks", s.webhookHandler.GetWebhookSettings)
			admin.PUT("/settings/webhooks", s.webhookHandler.UpdateWebhookSettings)
		}

		if s.patHandler != nil {
			admin.GET("/settings/pat", s.patHandler.GetPATSettings)
			admin.PUT("/settings/pat", s.patHandler.UpdatePATSettings)
		}

		if s.releasesHandler != nil {
			admin.GET("/settings/update_check", s.releasesHandler.GetUpdateCheckSettings)
			admin.PUT("/settings/update_check", s.releasesHandler.UpdateUpdateCheckSettings)
		}

		if s.assistantHandler != nil {
			admin.GET("/settings/assistant", s.assistantHandler.GetAssistantSettings)
			admin.PUT("/settings/assistant", s.assistantHandler.UpdateAssistantSettings)
			admin.POST("/settings/assistant/test", s.assistantHandler.TestAssistantSettings)
		}

		// Admin data import
		if s.importHandler != nil {
			admin.POST("/import/plane", s.importHandler.ImportPlane)
		}
	}
}

// demoSettings exposes the demo login so /signin can prefill it; empty unless DEMO_MODE is on.
func demoSettings(c *echo.Context) error {
	email, password := os.Getenv("DEMO_USER_EMAIL"), os.Getenv("DEMO_USER_PASSWORD")
	if !demo.Enabled() || email == "" || password == "" {
		return c.JSON(http.StatusOK, map[string]any{"enabled": false})
	}
	return c.JSON(http.StatusOK, map[string]any{"enabled": true, "identifier": email, "password": password})
}

func healthCheck(c *echo.Context) error {
	return c.JSON(http.StatusOK, map[string]string{
		"status":  "ok",
		"version": buildinfo.Version,
	})
}

func (s *Server) healthCheckDetailed(c *echo.Context) error {
	resp := HealthResponse{
		API:     true,
		DB:      false,
		Version: buildinfo.Version,
	}

	// Check database connection with timeout
	if s.db != nil {
		ctx, cancel := context.WithTimeout(c.Request().Context(), 3*time.Second)
		defer cancel()

		if err := s.db.PingContext(ctx); err == nil {
			resp.DB = true
		}
	}

	resp.All = resp.API && resp.DB

	return c.JSON(http.StatusOK, resp)
}
