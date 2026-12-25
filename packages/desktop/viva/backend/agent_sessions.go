package backend

import (
	"context"
	"errors"
	"slices"
)

func (r *Memory) agentSessions(ctx context.Context, project, id, platform string, limit, offset int) (M, error) {
	result := M{}
	err := r.store.View(func(tx *Store) error {
		scope, err := readRelayScope(tx, M{"project": project}, true)
		if err != nil {
			return err
		}
		if id == "" {
			rows, err := tx.Query(`SELECT id AS conversationId,platform,updated_at AS updatedAt FROM conversations
    WHERE id IN (SELECT value FROM json_each(?)) AND external_id NOT LIKE 'memodock-exchange-%'
    AND (?='' OR platform=?) ORDER BY updated_at DESC,id LIMIT ? OFFSET ?`, scope.ids, platform, platform, limit, offset)
			if err != nil {
				return err
			}
			result["items"] = append([]M{}, rows...)
			return nil
		}
		if scope.scope[id] == nil {
			return errors.New("Session unavailable in this project")
		}
		rows, err := tx.Query(`SELECT m.seq,m.role,m.content,m.created_at AS createdAt
   FROM messages m JOIN conversations c ON c.id=m.conversation_id
   WHERE c.id=? AND c.external_id NOT LIKE 'memodock-exchange-%' AND m.role IN ('user','assistant')
   AND length(CAST(m.content AS BLOB))<=32000 ORDER BY m.seq DESC LIMIT ? OFFSET ?`, id, limit, offset)
		if err != nil {
			return err
		}
		messages := []M{}
		for _, row := range rows {
			if err := ctx.Err(); err != nil {
				return err
			}
			excerpt := memorySafe(str(row["content"]), project, nil)
			if excerpt == "" || blockedText(excerpt) {
				continue
			}
			item := pick(row, "seq", "role", "createdAt")
			item["excerpt"] = storeClip(excerpt, 800)
			messages = append(messages, item)
		}
		slices.Reverse(messages)
		result = M{"conversationId": id, "platform": scope.scope[id]["platform"], "messages": messages}
		return nil
	})
	return result, err
}
