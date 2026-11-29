package store

import (
	"context"
	"fmt"
)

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
