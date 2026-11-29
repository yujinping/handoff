package mdimport

import (
	"reflect"
	"strings"
	"testing"
)

const sample = `# 交接：单源配置收尾

- 仓库：gitee.com/yujinping8620/agents-skills
- 工作流：current@dsh
- 客户端：dsh
- 保存于：2026-11-29T12:56:11Z
- 分支 / 提交：main / 5c0fa1c

## 目标

把 handoff 的数据源收成一份，换机器不再靠 shell 环境变量。

## 当前状态

配置包与收编命令写完了，CLI 主流程刚接上。

## 下一步

1. 补 README
2. 在真实库上跑一遍

## 相关文件

- internal/config/config.go：唯一的配置文件解析
- internal/cli/migrate.go：搬待接手

## 已做决定

- 配置文件放在 ~/.handoff/config.toml
- 不静默回退

## 未决问题

- token 要不要也进 config
`

func TestParseSample(t *testing.T) {
	doc, err := Parse([]byte(sample))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if doc.Title != "单源配置收尾" {
		t.Errorf("Title = %q", doc.Title)
	}
	if doc.Repo != "gitee.com/yujinping8620/agents-skills" {
		t.Errorf("Repo = %q", doc.Repo)
	}
	if doc.Workstream != "current@dsh" || doc.Client != "dsh" {
		t.Errorf("workstream/client = %q/%q", doc.Workstream, doc.Client)
	}
	if doc.Branch != "main / 5c0fa1c" {
		t.Errorf("Branch = %q", doc.Branch)
	}
	if doc.Goal != "把 handoff 的数据源收成一份，换机器不再靠 shell 环境变量。" {
		t.Errorf("Goal = %q", doc.Goal)
	}
	if len(doc.NextSteps) != 2 || doc.NextSteps[0] != "补 README" {
		t.Errorf("NextSteps = %#v", doc.NextSteps)
	}
	if len(doc.Files) != 2 || doc.Files[1] != "internal/cli/migrate.go：搬待接手" {
		t.Errorf("Files = %#v", doc.Files)
	}
	if len(doc.Decisions) != 2 || len(doc.OpenQuestions) != 1 {
		t.Errorf("Decisions/Open = %#v / %#v", doc.Decisions, doc.OpenQuestions)
	}
}

func TestParseToleratesCRLFAndBOM(t *testing.T) {
	in := "\ufeff" + sample
	in = strings.ReplaceAll(in, "\n", "\r\n")
	doc, err := Parse([]byte(in))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if doc.Repo != "gitee.com/yujinping8620/agents-skills" {
		t.Errorf("Repo = %q", doc.Repo)
	}
	if doc.Goal == "" {
		t.Error("Goal is empty")
	}
}

func TestParseRejectsNonHandoff(t *testing.T) {
	for _, in := range []string{
		"# 随便一篇笔记\n\n正文。\n",
		"## 目标\n\n有目标但没仓库也没标题\n",
	} {
		if _, err := Parse([]byte(in)); err == nil {
			t.Errorf("Parse(%q) should fail", in)
		}
	}
}

func TestParseAcceptsTitleOnlyHeading(t *testing.T) {
	doc, err := Parse([]byte("# 交接：只有目标\n\n- 仓库：github.com/a/b\n\n## 目标\n\n继续。\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if doc.Title != "只有目标" || doc.Repo != "github.com/a/b" {
		t.Errorf("doc = %#v", doc)
	}
}

func TestParseBulletsKeepNumbers(t *testing.T) {
	doc, err := Parse([]byte("# t\n\n- 仓库：a/b\n\n## 目标\n\nx\n\n## 下一步\n\n1. 第一步\n- 第二步\n* 第三步\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := []string{"第一步", "第二步", "第三步"}
	if !reflect.DeepEqual(doc.NextSteps, want) {
		t.Errorf("NextSteps = %#v, want %#v", doc.NextSteps, want)
	}
}
