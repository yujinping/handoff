package store

import (
	"context"
	"fmt"
)

// Stats 是本机数据库的规模概览，供 doctor 与排障使用。
type Stats struct {
	Projects int `json:"projects"`
	// Pending 是“每个 workstream 最新一条且未确认”的交接数，与 list 的口径一致。
	Pending int `json:"pending"`
	Tokens  int `json:"tokens"`
}

// Stats 统计项目、待接手与可用 token 数量。只读，不改变任何数据。
func (s *Store) Stats(ctx context.Context) (Stats, error) {
	var st Stats
	err := s.db.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) FROM projects),
			(SELECT COUNT(*) FROM handoffs h
			   JOIN (SELECT project_id, workstream, MAX(revision) AS rev
			           FROM handoffs
			          GROUP BY project_id, workstream) latest
			     ON latest.project_id = h.project_id
			    AND latest.workstream = h.workstream
			    AND latest.rev = h.revision
			  WHERE h.acked_at IS NULL),
			(SELECT COUNT(*) FROM tokens WHERE revoked_at IS NULL)`,
	).Scan(&st.Projects, &st.Pending, &st.Tokens)
	if err != nil {
		return Stats{}, fmt.Errorf("store: 统计数据库: %w", err)
	}
	return st, nil
}
