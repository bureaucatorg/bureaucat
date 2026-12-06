package handlers

import (
	"context"
	"log"
	"slices"

	"github.com/google/uuid"

	"bureaucat/internal/notifier"
	"bureaucat/internal/store"
)

// followMentions keeps the mentioned users who can open the project (dropping the actor),
// makes them follow the task so they receive its in-app and email notifications, and returns them.
func followMentions(ctx context.Context, q store.Querier, projectID, taskID, actorID uuid.UUID, ids []uuid.UUID) []uuid.UUID {
	ids = slices.DeleteFunc(slices.Clone(ids), func(id uuid.UUID) bool { return id == actorID })
	if len(ids) == 0 {
		return nil
	}
	allowed, err := q.ListProjectMentionable(ctx, store.ListProjectMentionableParams{UserIds: ids, ProjectID: projectID})
	if err != nil {
		log.Printf("mentions: failed to resolve mentioned users on task %s: %v", taskID, err)
		return nil
	}
	for _, id := range allowed {
		if err := q.FollowTask(ctx, store.FollowTaskParams{TaskID: taskID, UserID: id}); err != nil {
			log.Printf("mentions: failed to make user %s follow task %s: %v", id, taskID, err)
		}
	}
	return allowed
}

// notifyMentions sends the "mentioned you" message through the external notifier providers.
func notifyMentions(ctx context.Context, svc *notifier.Service, q store.Querier, ids []uuid.UUID, actorID uuid.UUID, projectKey string, taskNum int, taskTitle, baseURL string) {
	if svc == nil || len(ids) == 0 {
		return
	}
	actor, _ := q.GetUserByID(ctx, actorID)
	actorName := actor.FirstName + " " + actor.LastName
	if actorName == " " {
		actorName = actor.Username
	}
	for _, id := range ids {
		svc.Notify(ctx, notifier.Notification{
			Event:       notifier.EventMentioned,
			RecipientID: id,
			ActorName:   actorName,
			ProjectKey:  projectKey,
			TaskNumber:  taskNum,
			TaskTitle:   taskTitle,
			BaseURL:     baseURL,
		})
	}
}
