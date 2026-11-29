package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yujinping/handoff/internal/mdimport"
	gitrepo "github.com/yujinping/handoff/internal/repo"
	"github.com/yujinping/handoff/internal/service"
)

// cmdImportMD 把 .local/handoff 下的降级 markdown 收进当前源，收完改名归档。
func cmdImportMD(args []string) int {
	var c common
	var dir, repo string
	var keep, dry bool
	fs := newFlagSet("import-md")
	c.register(fs)
	fs.StringVar(&dir, "dir", "", "目录（默认 ./.local/handoff）")
	fs.StringVar(&repo, "repo", "", "覆盖文件表头里写的仓库")
	fs.BoolVar(&keep, "keep", false, "导入后保留原文件")
	fs.BoolVar(&dry, "dry-run", false, "只解析，不写入")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if dir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return fail("%v", err)
		}
		dir = filepath.Join(cwd, ".local", "handoff")
	}
	paths, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil {
		return fail("%v", err)
	}
	if len(paths) == 0 {
		fmt.Printf("%s 下没有 .md 文件。\n", dir)
		return 0
	}
	sort.Strings(paths)

	b, closeFn, err := openBackend(c)
	if err != nil {
		return fail("%v", err)
	}
	defer closeFn()

	imported, failed := 0, 0
	for _, p := range paths {
		name := filepath.Base(p)
		data, err := os.ReadFile(p)
		if err != nil {
			fmt.Fprintf(os.Stderr, "! %s：%v\n", name, err)
			failed++
			continue
		}
		doc, err := mdimport.Parse(data)
		if err != nil {
			fmt.Fprintf(os.Stderr, "! %s：%v\n", name, err)
			failed++
			continue
		}
		key, err := importRepo(repo, doc.Repo)
		if err != nil {
			fmt.Fprintf(os.Stderr, "! %s：%v\n", name, err)
			failed++
			continue
		}
		in := importInput(doc, key, name)
		if dry {
			fmt.Printf("%s\t%s\t%s\t%s\n", name, key, in.Workstream, firstLine(in.Goal))
			continue
		}
		saved, err := b.Save(context.Background(), in)
		if err != nil {
			fmt.Fprintf(os.Stderr, "! %s：写入失败：%v\n", name, err)
			failed++
			continue
		}
		fmt.Printf("%s\t%s\t%s\trev %d\n", name, key, in.Workstream, saved.Revision)
		imported++
		if !keep {
			if err := os.Rename(p, p+".imported"); err != nil {
				fmt.Fprintf(os.Stderr, "  警告：%s 已导入，但改名归档失败：%v\n", name, err)
			}
		}
	}
	if dry {
		fmt.Printf("\n%d 个文件（dry-run，未写入）。\n", len(paths))
		return 0
	}
	fmt.Printf("\n收编 %d 份", imported)
	if failed > 0 {
		fmt.Printf("，失败 %d 份", failed)
	}
	if !keep && imported > 0 {
		fmt.Print("；原文件已改名 *.md.imported")
	}
	fmt.Println("。")
	if failed > 0 {
		return 1
	}
	return 0
}

func importRepo(explicit, fromDoc string) (string, error) {
	if s := strings.TrimSpace(explicit); s != "" {
		key, err := gitrepo.Normalize(s)
		if err != nil {
			return "", fmt.Errorf("--repo %q：%w", s, err)
		}
		return key, nil
	}
	if s := strings.TrimSpace(fromDoc); s != "" {
		key, err := gitrepo.Normalize(s)
		if err != nil {
			return "", fmt.Errorf("表头里的仓库 %q 不合法：%w", s, err)
		}
		return key, nil
	}
	key, err := gitrepo.Detect(".")
	if err != nil {
		return "", errors.New("文件里没写仓库，当前目录也不是 git 仓库；用 --repo 指定")
	}
	return key, nil
}

func importInput(doc mdimport.Doc, repo, name string) service.SaveInput {
	client := strings.TrimSpace(doc.Client)
	if client == "" {
		client = "md"
	}
	ws := strings.TrimSpace(doc.Workstream)
	if ws == "" {
		ws = "current@" + client
	}
	goal := strings.TrimSpace(doc.Goal)
	if goal == "" {
		goal = strings.TrimSpace(doc.Title)
	}
	if goal == "" {
		goal = "（从 " + name + " 导入）"
	}
	state := strings.TrimSpace(doc.State)
	if state == "" {
		state = "（从 " + name + " 导入）"
	}
	return service.SaveInput{
		Repo:          repo,
		Workstream:    ws,
		Client:        client,
		Goal:          goal,
		State:         state,
		NextSteps:     doc.NextSteps,
		Files:         doc.Files,
		Decisions:     doc.Decisions,
		OpenQuestions: doc.OpenQuestions,
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len([]rune(s)) > 50 {
		s = string([]rune(s)[:50]) + "…"
	}
	return s
}
