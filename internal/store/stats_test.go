package store

import (
	"context"
	"testing"
	"time"
)

func TestStatsCountsLatestPendingPerWorkstream(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	now := time.Now()

	p, err := s.EnsureProject(ctx, "github.com/a/b", "b", now)
	if err != nil {
		t.Fatal(err)
	}
	save := func(workstream string) {
		t.Helper()
		if _, err := s.SaveHandoff(ctx, &Handoff{
			ProjectID: p.ID, Workstream: workstream, Goal: "目标", State: "进展",
		}); err != nil {
			t.Fatalf("SaveHandoff(%s): %v", workstream, err)
		}
	}
	// w1 存两条：rev1 与 rev2 都未确认，但只有最新的 rev2 算待接手。
	save("w1")
	save("w1")
	save("w2")

	st, err := s.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Projects != 1 || st.Pending != 2 || st.Tokens != 0 {
		t.Fatalf("stats = %+v, want projects=1 pending=2 tokens=0", st)
	}

	if _, err := s.AckHandoff(ctx, p.ID, "w1", "tester", now); err != nil {
		t.Fatalf("AckHandoff: %v", err)
	}
	if st, err = s.Stats(ctx); err != nil {
		t.Fatal(err)
	}
	if st.Pending != 1 {
		t.Fatalf("pending after ack = %d, want 1", st.Pending)
	}
}
