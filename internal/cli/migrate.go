package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/yujinping/handoff/internal/backend"
	"github.com/yujinping/handoff/internal/config"
	"github.com/yujinping/handoff/internal/httpapi"
	"github.com/yujinping/handoff/internal/service"
	"github.com/yujinping/handoff/internal/store"
)

// migrateSide 是一个可读可写的源，外加它认识的仓库列表。
type migrateSide struct {
	b        backend.Backend
	projects func(context.Context) ([]string, error)
	close    func()
}

func openSide(ctx context.Context, mode string, c common) (migrateSide, error) {
	switch mode {
	case "local":
		st, err := store.Open(c.db)
		if err != nil {
			return migrateSide{}, err
		}
		return migrateSide{
			b: service.New(st),
			projects: func(ctx context.Context) ([]string, error) {
				ps, err := st.ListProjects(ctx)
				if err != nil {
					return nil, err
				}
				out := make([]string, 0, len(ps))
				for _, p := range ps {
					out = append(out, p.RemoteKey)
				}
				sort.Strings(out)
				return out, nil
			},
			close: func() { _ = st.Close() },
		}, nil
	case "remote":
		if c.server == "" {
			return migrateSide{}, fmt.Errorf("remote 源需要地址：在 %s 里填 server，或设 HANDOFF_SERVER", config.Path())
		}
		tok := c.token
		if tok == "" {
			tok = readTokenFile()
		}
		if tok == "" {
			return migrateSide{}, errors.New("remote 源需要 token：放进 token 文件，或用 --token、HANDOFF_TOKEN 指定")
		}
		return migrateSide{b: httpapi.NewClient(c.server, tok), close: func() {}}, nil
	default:
		return migrateSide{}, fmt.Errorf("未知的源 %q：只能是 local 或 remote", mode)
	}
}

// cmdMigrate 把源里的待接手交接搬到另一个源，并在源上确认掉。
func cmdMigrate(args []string) int {
	var c common
	var from, to, repo string
	var dry bool
	fs := newFlagSet("migrate")
	c.register(fs)
	fs.StringVar(&from, "from", "", "源：local 或 remote")
	fs.StringVar(&to, "to", "", "目标：local 或 remote")
	fs.StringVar(&repo, "repo", "", "只搬这个仓库；不填则搬源里全部仓库（remote 源必须填）")
	fs.BoolVar(&dry, "dry-run", false, "只列出来，不写入")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if from == "" || to == "" {
		fmt.Fprintln(os.Stderr, "用法：handoff migrate --from local|remote --to local|remote [--repo R] [--dry-run]")
		return 2
	}
	if from == to {
		fmt.Fprintln(os.Stderr, "handoff migrate: --from 和 --to 不能相同")
		return 2
	}

	ctx := context.Background()
	src, err := openSide(ctx, from, c)
	if err != nil {
		return fail("源 %s：%v", from, err)
	}
	defer src.close()
	dst, err := openSide(ctx, to, c)
	if err != nil {
		return fail("目标 %s：%v", to, err)
	}
	defer dst.close()

	repos := []string{repo}
	if repo == "" {
		if src.projects == nil {
			return fail("从 remote 搬出时要用 --repo 指定仓库（远程接口暂不支持枚举仓库）")
		}
		repos, err = src.projects(ctx)
		if err != nil {
			return fail("列出源仓库：%v", err)
		}
		if len(repos) == 0 {
			fmt.Println("源里没有待接手的交接。")
			return 0
		}
	}

	moved, skipped, failed := 0, 0, 0
	for _, r := range repos {
		items, err := src.b.List(ctx, r, 500)
		if err != nil {
			fmt.Fprintf(os.Stderr, "! %s：%v\n", r, err)
			failed++
			continue
		}
		for _, it := range items {
			h, err := src.b.Load(ctx, r, it.Workstream)
			if err != nil {
				fmt.Fprintf(os.Stderr, "! %s %s：%v\n", r, it.Workstream, err)
				failed++
				continue
			}
			// 目标里已经有同 workstream 的同版或更新版本：源上这条是旧的，
			// 只确认掉，不要覆盖目标。
			if cur, err := dst.b.Load(ctx, r, it.Workstream); err == nil && cur.Revision >= h.Revision {
				if dry {
					fmt.Printf("%s\t%s\trev %d 已在目标（rev %d），会跳过\n", r, it.Workstream, h.Revision, cur.Revision)
					continue
				}
				if _, err := src.b.Ack(ctx, r, it.Workstream, "migrate"); err != nil {
					fmt.Fprintf(os.Stderr, "! %s %s：目标已有 rev %d，但确认源失败：%v\n", r, it.Workstream, cur.Revision, err)
					failed++
					continue
				}
				fmt.Printf("%s\t%s\trev %d 已在目标（rev %d），只确认源\n", r, it.Workstream, h.Revision, cur.Revision)
				skipped++
				continue
			}
			if dry {
				fmt.Printf("%s\t%s\trev %d（dry-run）\n", r, it.Workstream, h.Revision)
				continue
			}
			saved, err := dst.b.Save(ctx, inputFrom(h, r))
			if err != nil {
				fmt.Fprintf(os.Stderr, "! %s %s：写入目标失败：%v\n", r, it.Workstream, err)
				failed++
				continue
			}
			if _, err := src.b.Ack(ctx, r, it.Workstream, "migrate"); err != nil {
				fmt.Fprintf(os.Stderr, "! %s %s：已写入目标 rev %d，但确认源失败：%v\n", r, it.Workstream, saved.Revision, err)
				failed++
				continue
			}
			fmt.Printf("%s\t%s\trev %d → %s rev %d\n", r, it.Workstream, h.Revision, to, saved.Revision)
			moved++
		}
	}
	if dry {
		return 0
	}
	fmt.Printf("\n搬了 %d 条", moved)
	if skipped > 0 {
		fmt.Printf("，跳过 %d 条（目标已有）", skipped)
	}
	if failed > 0 {
		fmt.Printf("，失败 %d 条", failed)
	}
	fmt.Println("；源的副本已确认，不会再出现在待接手列表里。")
	if failed > 0 {
		return 1
	}
	return 0
}

func inputFrom(h *store.Handoff, repo string) service.SaveInput {
	return service.SaveInput{
		Repo:          repo,
		Workstream:    h.Workstream,
		Client:        h.Client,
		SessionID:     h.SessionID,
		Goal:          h.Goal,
		State:         h.State,
		NextSteps:     h.NextSteps,
		Files:         h.Files,
		Decisions:     h.Decisions,
		OpenQuestions: h.OpenQuestions,
	}
}
