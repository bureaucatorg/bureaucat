-- name: CreateAssistantConversation :one
INSERT INTO assistant_conversations (user_id, title)
VALUES ($1, $2)
RETURNING *;

-- name: ListAssistantConversations :many
SELECT * FROM assistant_conversations
WHERE user_id = $1
ORDER BY updated_at DESC
LIMIT 100;

-- name: GetAssistantConversation :one
SELECT * FROM assistant_conversations
WHERE id = $1 AND user_id = $2;

-- name: DeleteAssistantConversation :execrows
DELETE FROM assistant_conversations
WHERE id = $1 AND user_id = $2;

-- name: RenameAssistantConversation :execrows
UPDATE assistant_conversations
SET title = $3
WHERE id = $1 AND user_id = $2;

-- name: TouchAssistantConversation :exec
UPDATE assistant_conversations
SET updated_at = NOW(),
    title = CASE WHEN title = '' THEN sqlc.arg(title)::text ELSE title END
WHERE id = sqlc.arg(id);

-- name: CreateAssistantMessage :one
INSERT INTO assistant_messages (conversation_id, role, content, tool_calls, tool_call_id, tool_name, attachments, meta)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: ListAssistantMessages :many
SELECT * FROM assistant_messages
WHERE conversation_id = $1
ORDER BY seq;

-- name: GetAssistantToolOutput :one
SELECT content FROM assistant_messages
WHERE conversation_id = $1 AND role = 'tool' AND tool_call_id = $2
ORDER BY seq DESC
LIMIT 1;

-- name: GetAssistantMattermostThread :one
SELECT conversation_id FROM assistant_mattermost_threads
WHERE root_post_id = $1 AND user_id = $2;

-- name: CreateAssistantMattermostThread :exec
INSERT INTO assistant_mattermost_threads (root_post_id, user_id, conversation_id)
VALUES ($1, $2, $3)
ON CONFLICT (root_post_id, user_id) DO UPDATE SET conversation_id = EXCLUDED.conversation_id;
