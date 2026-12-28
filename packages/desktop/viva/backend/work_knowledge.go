package backend

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

const knowledgeSchema = `
  CREATE TABLE IF NOT EXISTS work_documents (
    id TEXT PRIMARY KEY, project TEXT NOT NULL, name TEXT NOT NULL, digest TEXT NOT NULL,
    attachment TEXT NOT NULL, size INTEGER NOT NULL, chunks INTEGER NOT NULL, created TEXT NOT NULL,
    shared INTEGER NOT NULL DEFAULT 0, author TEXT NOT NULL DEFAULT '', original BLOB
  );
  CREATE INDEX IF NOT EXISTS work_docs_project ON work_documents(project,created DESC);
  CREATE VIRTUAL TABLE IF NOT EXISTS work_fts USING fts5(
    document UNINDEXED, part UNINDEXED, heading UNINDEXED, body UNINDEXED,
    title_tokens, body_tokens, tokenize='unicode61'
  );
  CREATE TABLE IF NOT EXISTS work_vectors (
    document TEXT NOT NULL REFERENCES work_documents(id) ON DELETE CASCADE,
    part INTEGER NOT NULL, vector BLOB NOT NULL, PRIMARY KEY(document,part)
  );
`

func (s *Store) projectAttachments(project string, offset int) ([]M, error) {
	var files []M
	err := s.View(func(tx *Store) error {
		scope, err := readRelayScope(tx, M{"project": project}, true)
		if err != nil {
			return err
		}
		files, err = tx.Query(`SELECT a.id,a.filename,a.size_bytes size,a.conversation_id conversationId,m.seq,
			EXISTS(SELECT 1 FROM work_documents d WHERE d.project=? AND d.attachment=a.id AND d.digest=a.sha256) indexedFile
			FROM attachments a JOIN messages m ON m.id=a.message_id
			WHERE a.conversation_id IN (SELECT value FROM json_each(?)) AND a.local_path<>'' AND a.size_bytes BETWEEN 1 AND ?
			AND (lower(a.filename) GLOB '*.md' OR lower(a.filename) GLOB '*.markdown' OR lower(a.filename) GLOB '*.txt'
			OR lower(a.filename) GLOB '*.pdf' OR lower(a.filename) GLOB '*.csv' OR lower(a.filename) GLOB '*.xml'
			OR lower(a.filename) GLOB '*.json' OR lower(a.filename) GLOB '*.html' OR lower(a.filename) GLOB '*.htm')
			ORDER BY a.created_at DESC,a.id LIMIT 50 OFFSET ?`, project, scope.ids, knowledgeLimit, max(0, offset))
		return err
	})
	return files, err
}

func (s *Store) scopedAttachment(project, id string) (M, error) {
	scope, e := readRelayScope(s, M{"project": project}, true)
	if e != nil {
		return nil, e
	}
	file, e := s.Attachment(id)
	if e != nil {
		return nil, e
	}
	if scope.scope[str(file["conversationId"])] == nil || !zipDigest.MatchString(str(file["sha256"])) {
		return nil, errContextStale
	}
	return file, nil
}

func (s *Store) indexAttachment(ctx context.Context, project, id string) (M, error) {
	var file M
	if err := s.View(func(tx *Store) error {
		var e error
		file, e = tx.scopedAttachment(project, id)
		return e
	}); err != nil {
		return nil, err
	}
	data := readLocalMedia(s.Dir, str(file["localPath"]), knowledgeLimit)
	if len(data) == 0 || vaultDigest(data) != file["sha256"] {
		return nil, errContextStale
	}
	return s.indexDocument(ctx, project, str(file["filename"]), id, "", data, false)
}

func (s *Store) indexDocument(ctx context.Context, project, name, attachment, author string, raw []byte, shared bool) (M, error) {
	if !contextProject(project) {
		return nil, errContextProject
	}
	if len(raw) == 0 || len(raw) > knowledgeLimit || !workFilename(name) {
		return nil, errDocument
	}
	digest := vaultDigest(raw)
	id := StableID("knowledge", jsonText([]any{project, digest, attachment, author, strings.ToLower(filepath.Ext(name)), shared}))
	result := M{"id": id, "name": name, "size": len(raw)}
	duplicate := func(db *Store) (bool, error) {
		existing, e := db.One("SELECT name,chunks,shared FROM work_documents WHERE project=? AND id=?", project, id)
		if e != nil || existing == nil {
			return false, e
		}
		// 已取消共享的副本不得通过重传相同内容读回文件名或重新发布。
		if shared && !truth(existing["shared"]) {
			return false, errWorkDenied
		}
		result["duplicate"], result["name"], result["chunks"] = true, existing["name"], existing["chunks"]
		return true, nil
	}
	if exists, e := duplicate(s); e != nil {
		return nil, e
	} else if exists {
		return result, nil
	}
	task, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	body, err := documentText(task, name, raw)
	if err != nil {
		return nil, err
	}
	if body == "" || len(body) > knowledgeLimit {
		return nil, errDocument
	}
	if err := s.checkWorkFile(name, raw, []byte(body)); err != nil {
		return nil, err
	}
	var original any = raw
	if attachment != "" {
		original = nil
	}
	err = s.Transaction(func(tx *Store) error {
		if attachment != "" {
			current, e := tx.scopedAttachment(project, attachment)
			if e != nil {
				return e
			}
			if current["sha256"] != digest || current["filename"] != name {
				return errContextStale
			}
		}
		n, e := tx.Changes(`INSERT INTO work_documents(id,project,name,digest,attachment,size,chunks,created,shared,author,original)
			VALUES(?,?,?,?,?,?,0,?,?,?,?) ON CONFLICT(id) DO NOTHING`, id, project, name, digest, attachment, len(raw), now(), shared, author, original)
		if e != nil {
			return e
		}
		if n == 0 {
			_, e = duplicate(tx)
			return e
		}
		parts := 0
		err := documentChunks(body, func(heading, part string) error {
			if task.Err() != nil {
				return task.Err()
			}
			parts++
			if parts > 100000 {
				return errors.New("分段过多，请拆分文件")
			}
			return tx.Exec(`INSERT INTO work_fts(document,part,heading,body,title_tokens,body_tokens)
				VALUES(?,?,?,?,?,?)`, id, parts, heading, part, TokenizeForFts(name+" "+heading), TokenizeForFts(part))
		})
		if err != nil {
			return err
		}
		if parts == 0 {
			return errDocument
		}
		result["chunks"] = parts
		return tx.Exec("UPDATE work_documents SET chunks=? WHERE id=?", parts, id)
	})
	return result, err
}

func (s *Store) removeDocument(project, id string) error {
	return s.Transaction(func(tx *Store) error {
		n, e := tx.Changes("DELETE FROM work_documents WHERE id=? AND project=?", id, project)
		if e != nil {
			return e
		}
		if n != 1 {
			return errContextStale
		}
		return tx.Exec("DELETE FROM work_fts WHERE document=?", id)
	})
}

// 附件引用只在原件内容和项目归属均匹配时可见，解绑或替换后不以旧索引继续提供正文。
const localKnowledgeScope = `d.project=? AND (d.attachment='' OR EXISTS(SELECT 1 FROM attachments a
		WHERE a.id=d.attachment AND a.sha256=d.digest AND a.local_path<>'' AND a.conversation_id IN (SELECT value FROM json_each(?))))`

func (s *Store) knowledgeScope(project string, team bool) (string, []any, error) {
	if team {
		return "d.project=? AND d.shared=1 AND d.attachment=''", []any{project}, nil
	}
	scope, e := readRelayScope(s, M{"project": project}, true)
	if e != nil {
		return "", nil, e
	}
	return localKnowledgeScope, []any{project, scope.ids}, nil
}

func (s *Store) documents(project string, team bool, offset int) ([]M, error) {
	where, args, e := s.knowledgeScope(project, team)
	if e != nil {
		return nil, e
	}
	return s.Query(`SELECT d.id,d.name,d.size,d.chunks,d.created,d.attachment,d.shared,d.author,
		(SELECT count(*) FROM work_vectors v WHERE v.document=d.id) vectors FROM work_documents d WHERE `+where+
		" ORDER BY d.created DESC,d.id LIMIT 50 OFFSET ?", append(args, max(0, offset))...)
}

const chunkSelect = `SELECT d.id documentId,d.name,d.attachment,f.part,f.heading,f.body text
	FROM work_fts f JOIN work_documents d ON d.id=f.document WHERE `

func (s *Store) chunk(project, id string, part int, team bool) (M, error) {
	where, args, e := s.knowledgeScope(project, team)
	if e != nil {
		return nil, e
	}
	r, e := s.One(chunkSelect+where+" AND d.id=? AND f.part=?", append(args, id, part)...)
	if e != nil {
		return nil, e
	}
	if r == nil {
		return nil, errContextStale
	}
	return r, nil
}

func (s *Store) knowledgeMatches(project, q string, team bool) ([]M, error) {
	where, args, e := s.knowledgeScope(project, team)
	if e != nil {
		return nil, e
	}
	terms := strings.Split(BuildFtsMatchQuery(q), " AND ")
	match := strings.Join(terms[:min(len(terms), 40)], " OR ")
	if match == "" {
		return s.Query(chunkSelect+where+" AND instr(f.body,?) ORDER BY d.created DESC LIMIT 40", append(args, q)...)
	}
	return s.Query(chunkSelect+where+` AND work_fts MATCH ?
		ORDER BY bm25(work_fts,0,0,0,0,3,1),d.created DESC LIMIT 40`, append(args, match)...)
}

func chunkKey(row M) string {
	return fmt.Sprintf("%s/%d", str(row["documentId"]), integer(row["part"]))
}
