package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/yujinping/handoff/internal/skillinstall"
	"github.com/yujinping/handoff/skills"
)

// skillName 是二进制内置的技能名，与 skills/ 下的目录同名。
const skillName = "handoff"

func cmdSkill(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "用法: handoff skill install [--dir D] [--check] [--force] [--json]")
		return 2
	}
	switch args[0] {
	case "install":
		return cmdSkillInstall(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "handoff: 未知 skill 子命令 %q\n", args[0])
		return 2
	}
}

func cmdSkillInstall(args []string) int {
	var dirs stringList
	var check, force, asJSON bool
	flags := newFlagSet("skill install")
	flags.Var(&dirs, "dir", "目标技能根目录，可重复；省略则自动探测本机客户端")
	flags.BoolVar(&check, "check", false, "只比对是否一致，不写文件")
	flags.BoolVar(&force, "force", false, "覆盖本地版本更高的副本")
	flags.BoolVar(&asJSON, "json", false, "输出 JSON")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	var targets []skillinstall.Target
	for _, d := range dirs {
		p := expandPath(d)
		targets = append(targets, skillinstall.Target{Name: targetName(p), Path: p})
	}
	if len(targets) == 0 {
		targets = skillinstall.Known()
	}
	if len(targets) == 0 {
		return fail("没找到本机 AI 客户端技能目录：用 --dir 指定一个")
	}

	srcVersion := ""
	if data, err := skills.Files.ReadFile(skillName + "/" + skillinstall.SkillFile); err == nil {
		srcVersion = skillinstall.Version(data)
	}

	results, err := skillinstall.Install(skills.Files, skillName, targets, skillinstall.Options{Check: check, Force: force})
	if err != nil {
		return fail("%v", err)
	}

	if asJSON {
		if code := printJSON(skillResultsJSON(results)); code != 0 {
			return code
		}
		return skillExitCode(results, check)
	}

	home, _ := os.UserHomeDir()
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "TARGET\tPATH\tSTATE")
	for _, r := range results {
		fmt.Fprintf(tw, "%s\t%s\t%s\n", r.Name, tildify(r.Path, home), r.State)
		if r.Err != nil {
			fmt.Fprintf(os.Stderr, "handoff: %s: %v\n", r.Name, r.Err)
		}
	}
	_ = tw.Flush()

	newer := 0
	for _, r := range results {
		if r.State == skillinstall.LocalNewer {
			newer++
		}
	}
	if newer > 0 {
		if check {
			fmt.Printf("\n%d 个目录的本地副本版本比内置（%s）更新，无需处理。\n", newer, skillVersionLabel(srcVersion))
		} else {
			fmt.Printf("\n%d 个目录的副本版本比内置（%s）更新，已跳过；需要覆盖加 --force。\n", newer, skillVersionLabel(srcVersion))
		}
	}
	if check {
		fmt.Printf("\n技能 %s（内置 %s）比对完成；不一致时运行 handoff skill install\n", skillName, skillVersionLabel(srcVersion))
	} else if newer > 0 {
		fmt.Printf("\n技能 %s（内置 %s）已处理 %d 个目录，其中 %d 个保留本地更高版本。\n", skillName, skillVersionLabel(srcVersion), len(results), newer)
	} else {
		fmt.Printf("\n技能 %s（内置 %s）已装到 %d 个目录；新开的会话即可使用。\n", skillName, skillVersionLabel(srcVersion), len(results))
	}
	return skillExitCode(results, check)
}

type skillResultJSON struct {
	Target string `json:"target"`
	Path   string `json:"path"`
	State  string `json:"state"`
	Files  int    `json:"files"`
	Ok     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
}

func skillResultsJSON(results []skillinstall.Result) []skillResultJSON {
	out := make([]skillResultJSON, 0, len(results))
	for _, r := range results {
		item := skillResultJSON{
			Target: r.Name,
			Path:   r.Path,
			State:  r.State.String(),
			Files:  r.Files,
			Ok:     r.State.OK(),
		}
		if r.Err != nil {
			item.Error = r.Err.Error()
		}
		out = append(out, item)
	}
	return out
}

func skillExitCode(results []skillinstall.Result, check bool) int {
	for _, r := range results {
		if r.Err != nil {
			return 1
		}
		if check && !r.State.OK() {
			return 1
		}
	}
	return 0
}

// skillVersionLabel 把版本号格式化成展示用文案。
func skillVersionLabel(v string) string {
	if v == "" {
		return "无版本号"
	}
	return "v" + v
}

// targetName 给 --dir 指定的目标一个可读的名字：~/.agents/skills -> agents。
func targetName(p string) string {
	base := filepath.Base(p)
	if base == "skills" {
		if parent := filepath.Base(filepath.Dir(p)); parent != "." && parent != string(filepath.Separator) {
			return strings.TrimPrefix(parent, ".")
		}
	}
	return base
}

// tildify 把 home 前缀缩成 ~，让表格里的长路径短一些。
func tildify(p, home string) string {
	if home == "" {
		return p
	}
	if p == home {
		return "~"
	}
	if strings.HasPrefix(p, home+string(filepath.Separator)) {
		return "~" + string(filepath.Separator) + strings.TrimPrefix(p, home+string(filepath.Separator))
	}
	return p
}
