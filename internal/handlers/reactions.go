package handlers

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"bureaucat/internal/auth"
	"bureaucat/internal/store"
)

const maxReactionEmojis = 20

// ReactionUser is someone who reacted with an emoji.
type ReactionUser struct {
	ID        uuid.UUID `json:"id"`
	Username  string    `json:"username"`
	FirstName string    `json:"first_name"`
	LastName  string    `json:"last_name"`
	AvatarURL *string   `json:"avatar_url,omitempty"`
}

// ReactionSummary groups the reactions on a task or comment by emoji.
type ReactionSummary struct {
	Emoji   string         `json:"emoji"`
	Count   int            `json:"count"`
	Reacted bool           `json:"reacted"`
	Users   []ReactionUser `json:"users"`
}

// TaskReactionsResponse holds the reactions on a task and on each of its comments.
type TaskReactionsResponse struct {
	Task     []ReactionSummary            `json:"task"`
	Comments map[string][]ReactionSummary `json:"comments"`
}

// ReactionRequest names the emoji to react with.
type ReactionRequest struct {
	Emoji string `json:"emoji"`
}

type reactionRow struct {
	emoji string
	user  ReactionUser
}

func summarizeReactions(rows []reactionRow, viewer uuid.UUID) []ReactionSummary {
	out := []ReactionSummary{}
	index := map[string]int{}
	for _, r := range rows {
		i, ok := index[r.emoji]
		if !ok {
			i = len(out)
			index[r.emoji] = i
			out = append(out, ReactionSummary{Emoji: r.emoji, Users: []ReactionUser{}})
		}
		out[i].Count++
		out[i].Users = append(out[i].Users, r.user)
		if r.user.ID == viewer {
			out[i].Reacted = true
		}
	}
	return out
}

func isEmojiBase(r rune) bool {
	switch {
	case r == 0x00A9, r == 0x00AE, r == 0x203C, r == 0x2049, r == 0x2122, r == 0x2139,
		r == 0x24C2, r == 0x3030, r == 0x303D, r == 0x3297, r == 0x3299:
		return true
	case r >= 0x2194 && r <= 0x21AA, r >= 0x231A && r <= 0x23FF, r >= 0x25AA && r <= 0x27BF,
		r >= 0x2934 && r <= 0x2935, r >= 0x2B05 && r <= 0x2B55, r >= 0x1F000 && r <= 0x1FAFF:
		return true
	}
	return false
}

func isEmojiJoiner(r rune) bool {
	return r == 0x200D || r == 0xFE0E || r == 0xFE0F || (r >= 0xE0020 && r <= 0xE007F)
}

// validEmoji accepts a single emoji sequence (incl. ZWJ, skin tones, flags, keycaps) and nothing else.
func validEmoji(s string) bool {
	if s == "" || len(s) > 64 || !utf8.ValidString(s) {
		return false
	}
	keycap := strings.ContainsRune(s, 0x20E3)
	hasBase := false
	for _, r := range s {
		switch {
		case isEmojiBase(r):
			hasBase = true
		case keycap && (r == '#' || r == '*' || (r >= '0' && r <= '9')):
			hasBase = true
		case isEmojiJoiner(r), r == 0x20E3:
		default:
			return false
		}
	}
	return hasBase
}

type reactionTarget struct {
	userID    uuid.UUID
	taskID    uuid.UUID
	commentID uuid.UUID
}

func (h *CommentHandler) resolveReactionTarget(c *echo.Context, withComment bool) (reactionTarget, error) {
	var t reactionTarget
	projectID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderProjectID))
	if err != nil {
		return t, echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}
	t.userID, err = uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
	if err != nil {
		return t, echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}
	taskNum, err := strconv.Atoi(c.Param("taskNum"))
	if err != nil {
		return t, echo.NewHTTPError(http.StatusBadRequest, "invalid task number")
	}

	ctx := c.Request().Context()
	task, err := h.getTask(ctx, projectID, taskNum)
	if err != nil {
		return t, echo.NewHTTPError(http.StatusNotFound, "task not found")
	}
	t.taskID = task.ID

	if withComment {
		commentID, err := uuid.Parse(c.Param("commentId"))
		if err != nil {
			return t, echo.NewHTTPError(http.StatusBadRequest, "invalid comment ID")
		}
		comment, err := h.store.GetCommentByID(ctx, commentID)
		if err != nil || comment.TaskID != task.ID {
			return t, echo.NewHTTPError(http.StatusNotFound, "comment not found")
		}
		t.commentID = commentID
	}
	return t, nil
}

func (h *CommentHandler) taskReactions(ctx context.Context, taskID, viewer uuid.UUID) ([]ReactionSummary, error) {
	rows, err := h.store.ListTaskReactions(ctx, taskID)
	if err != nil {
		return nil, err
	}
	conv := make([]reactionRow, len(rows))
	for i, r := range rows {
		conv[i] = reactionRow{r.Emoji, ReactionUser{r.UserID, r.Username, r.FirstName, r.LastName, textToStringPtr(r.AvatarUrl)}}
	}
	return summarizeReactions(conv, viewer), nil
}

func (h *CommentHandler) commentReactions(ctx context.Context, commentID, viewer uuid.UUID) ([]ReactionSummary, error) {
	rows, err := h.store.ListCommentReactions(ctx, commentID)
	if err != nil {
		return nil, err
	}
	conv := make([]reactionRow, len(rows))
	for i, r := range rows {
		conv[i] = reactionRow{r.Emoji, ReactionUser{r.UserID, r.Username, r.FirstName, r.LastName, textToStringPtr(r.AvatarUrl)}}
	}
	return summarizeReactions(conv, viewer), nil
}

// ListReactions returns the reactions on a task and on each of its comments.
//
//	@Summary		List reactions
//	@Description	Returns emoji reactions on a task and its comments, grouped by emoji.
//	@Tags			Reactions
//	@Produce		json
//	@Param			projectKey	path		string	true	"Project key"
//	@Param			taskNum		path		int		true	"Task number"
//	@Success		200			{object}	TaskReactionsResponse
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Failure		500			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum}/reactions [get]
func (h *CommentHandler) ListReactions(c *echo.Context) error {
	t, err := h.resolveReactionTarget(c, false)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()

	taskSummary, err := h.taskReactions(ctx, t.taskID, t.userID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to list reactions")
	}
	rows, err := h.store.ListTaskCommentReactions(ctx, t.taskID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to list reactions")
	}
	byComment := map[uuid.UUID][]reactionRow{}
	for _, r := range rows {
		byComment[r.CommentID] = append(byComment[r.CommentID], reactionRow{r.Emoji, ReactionUser{r.UserID, r.Username, r.FirstName, r.LastName, textToStringPtr(r.AvatarUrl)}})
	}
	comments := make(map[string][]ReactionSummary, len(byComment))
	for id, rs := range byComment {
		comments[id.String()] = summarizeReactions(rs, t.userID)
	}

	return c.JSON(http.StatusOK, TaskReactionsResponse{Task: taskSummary, Comments: comments})
}

// AddTaskReaction reacts to a task with an emoji.
//
//	@Summary		Add task reaction
//	@Description	React to a task with an emoji. Returns the task's reactions.
//	@Tags			Reactions
//	@Accept			json
//	@Produce		json
//	@Param			projectKey	path		string			true	"Project key"
//	@Param			taskNum		path		int				true	"Task number"
//	@Param			body		body		ReactionRequest	true	"Emoji"
//	@Success		200			{array}		ReactionSummary
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Failure		500			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum}/reactions [post]
func (h *CommentHandler) AddTaskReaction(c *echo.Context) error {
	return h.setReaction(c, false, true)
}

// RemoveTaskReaction removes the current user's emoji reaction from a task.
//
//	@Summary		Remove task reaction
//	@Description	Remove your emoji reaction from a task. Returns the task's reactions.
//	@Tags			Reactions
//	@Produce		json
//	@Param			projectKey	path		string	true	"Project key"
//	@Param			taskNum		path		int		true	"Task number"
//	@Param			emoji		query		string	true	"Emoji"
//	@Success		200			{array}		ReactionSummary
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Failure		500			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum}/reactions [delete]
func (h *CommentHandler) RemoveTaskReaction(c *echo.Context) error {
	return h.setReaction(c, false, false)
}

// AddCommentReaction reacts to a comment with an emoji.
//
//	@Summary		Add comment reaction
//	@Description	React to a comment with an emoji. Returns the comment's reactions.
//	@Tags			Reactions
//	@Accept			json
//	@Produce		json
//	@Param			projectKey	path		string			true	"Project key"
//	@Param			taskNum		path		int				true	"Task number"
//	@Param			commentId	path		string			true	"Comment ID"
//	@Param			body		body		ReactionRequest	true	"Emoji"
//	@Success		200			{array}		ReactionSummary
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Failure		500			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum}/comments/{commentId}/reactions [post]
func (h *CommentHandler) AddCommentReaction(c *echo.Context) error {
	return h.setReaction(c, true, true)
}

// RemoveCommentReaction removes the current user's emoji reaction from a comment.
//
//	@Summary		Remove comment reaction
//	@Description	Remove your emoji reaction from a comment. Returns the comment's reactions.
//	@Tags			Reactions
//	@Produce		json
//	@Param			projectKey	path		string	true	"Project key"
//	@Param			taskNum		path		int		true	"Task number"
//	@Param			commentId	path		string	true	"Comment ID"
//	@Param			emoji		query		string	true	"Emoji"
//	@Success		200			{array}		ReactionSummary
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Failure		500			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum}/comments/{commentId}/reactions [delete]
func (h *CommentHandler) RemoveCommentReaction(c *echo.Context) error {
	return h.setReaction(c, true, false)
}

func (h *CommentHandler) setReaction(c *echo.Context, onComment, add bool) error {
	var emoji string
	if add {
		var req ReactionRequest
		if err := c.Bind(&req); err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
		}
		emoji = req.Emoji
	} else {
		emoji = c.QueryParam("emoji")
	}
	if !validEmoji(emoji) {
		return echo.NewHTTPError(http.StatusBadRequest, "emoji must be a single emoji")
	}

	t, err := h.resolveReactionTarget(c, onComment)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()

	if onComment {
		err = h.applyCommentReaction(ctx, t, emoji, add)
	} else {
		err = h.applyTaskReaction(ctx, t, emoji, add)
	}
	if err != nil {
		return err
	}

	var summary []ReactionSummary
	if onComment {
		summary, err = h.commentReactions(ctx, t.commentID, t.userID)
	} else {
		summary, err = h.taskReactions(ctx, t.taskID, t.userID)
	}
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to list reactions")
	}
	return c.JSON(http.StatusOK, summary)
}

var errTooManyReactions = echo.NewHTTPError(http.StatusBadRequest, "too many different reactions")

func (h *CommentHandler) applyTaskReaction(ctx context.Context, t reactionTarget, emoji string, add bool) error {
	if !add {
		if err := h.store.RemoveTaskReaction(ctx, store.RemoveTaskReactionParams{TaskID: t.taskID, UserID: t.userID, Emoji: emoji}); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to remove reaction")
		}
		return nil
	}
	n, err := h.store.AddTaskReaction(ctx, store.AddTaskReactionParams{TaskID: t.taskID, UserID: t.userID, Emoji: emoji, MaxEmojis: maxReactionEmojis})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to add reaction")
	}
	if n == 0 {
		reacted, err := h.store.HasTaskReaction(ctx, store.HasTaskReactionParams{TaskID: t.taskID, UserID: t.userID, Emoji: emoji})
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to add reaction")
		}
		if !reacted {
			return errTooManyReactions
		}
	}
	return nil
}

func (h *CommentHandler) applyCommentReaction(ctx context.Context, t reactionTarget, emoji string, add bool) error {
	if !add {
		if err := h.store.RemoveCommentReaction(ctx, store.RemoveCommentReactionParams{CommentID: t.commentID, UserID: t.userID, Emoji: emoji}); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to remove reaction")
		}
		return nil
	}
	n, err := h.store.AddCommentReaction(ctx, store.AddCommentReactionParams{CommentID: t.commentID, UserID: t.userID, Emoji: emoji, MaxEmojis: maxReactionEmojis})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to add reaction")
	}
	if n == 0 {
		reacted, err := h.store.HasCommentReaction(ctx, store.HasCommentReactionParams{CommentID: t.commentID, UserID: t.userID, Emoji: emoji})
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to add reaction")
		}
		if !reacted {
			return errTooManyReactions
		}
	}
	return nil
}
