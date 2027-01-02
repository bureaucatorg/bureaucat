package activity

import (
	"context"

	"github.com/google/uuid"
)

// webhookTypes are the activities queued for outgoing webhooks.
var webhookTypes = map[ActivityType]bool{
	TaskCreated:     true,
	TaskUpdated:     true,
	TaskDeleted:     true,
	TaskMoved:       true,
	StateChanged:    true,
	AssigneeAdded:   true,
	AssigneeRemoved: true,
	LabelAdded:      true,
	LabelRemoved:    true,
	CommentCreated:  true,
	CommentUpdated:  true,
	CommentDeleted:  true,
	BlockerAdded:    true,
	BlockerRemoved:  true,
	LinkAdded:       true,
	LinkRemoved:     true,
	PRLinked:        true,
	PRUnlinked:      true,
	PRStateChanged:  true,
}

type batchKey struct{}

// WithBatch groups all activity logged with ctx, so webhooks see one request as one change.
func WithBatch(ctx context.Context) context.Context {
	return context.WithValue(ctx, batchKey{}, uuid.New())
}

func batchID(ctx context.Context) uuid.UUID {
	if id, ok := ctx.Value(batchKey{}).(uuid.UUID); ok {
		return id
	}
	return uuid.New()
}
