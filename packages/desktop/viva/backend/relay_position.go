package backend

import stdmaps "maps"

// 仅当原消息身份、角色、正文和思考均相同，才把接力引用移到补入附件后的新序号。
// 同一事务内沿用原文指纹校验，已经失效的引用不能因补采重新生效。
func (s *Store) realignRelay(id string, shifted map[int]M) error {
	refs, err := s.Query(`SELECT message_id FROM relay_marks WHERE conversation_id=?
		UNION SELECT message_id FROM relay_proposals WHERE conversation_id=?
		UNION SELECT i.message_id FROM relay_items i JOIN messages m ON m.id=i.message_id WHERE m.conversation_id=?`, id, id, id)
	if err != nil {
		return err
	}
	needed := make(map[string]bool, len(refs))
	for _, ref := range refs {
		needed[str(ref["message_id"])] = true
	}
	positions := make(map[int]int, len(shifted))
	for seq, old := range shifted {
		positions[integer(old["seq"])] = seq
		if !needed[str(old["id"])] {
			continue
		}
		next := stdmaps.Clone(old)
		next["seq"] = seq
		before, after := memoryStamp(old), memoryStamp(next)
		for _, sql := range []string{
			"UPDATE relay_marks SET stamp=? WHERE stamp=?",
			"UPDATE relay_marks SET retired_by=? WHERE retired_by=?",
			"UPDATE relay_items SET stamp=? WHERE stamp=?",
			"UPDATE relay_proposals SET stamp=? WHERE stamp=?",
		} {
			if err := s.Exec(sql, after, before); err != nil {
				return err
			}
		}
	}
	// 按保存时的序号一次性换算，避免前一条的新序号再次命中后一条旧序号。
	return s.Exec(`UPDATE relay_cursor SET seq=COALESCE((SELECT value FROM json_each(?) WHERE key=CAST(seq AS TEXT)),seq)
		WHERE conversation_id=?`, jsonText(positions), id)
}
