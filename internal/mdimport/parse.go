// Package mdimport 解析 `.local/handoff/*.md` 这种降级格式，把它收进数据库。
//
// 文件格式由 skills/handoff/SKILL.md 定义：一行标题、五个表头字段，然后六个
// 与数据库字段一一对应的二级标题。
package mdimport

import (
	"errors"
	"regexp"
	"strings"
)

// Doc 是一份从 markdown 里读出来的交接。
type Doc struct {
	Title         string
	Repo          string
	Workstream    string
	Client        string
	SavedAt       string
	Branch        string
	Goal          string
	State         string
	NextSteps     []string
	Files         []string
	Decisions     []string
	OpenQuestions []string
}

var sectionAliases = map[string]string{
	"目标":   "goal",
	"当前状态": "state",
	"进展":   "state",
	"下一步":  "next",
	"相关文件": "files",
	"已做决定": "decisions",
	"决定":   "decisions",
	"未决问题": "open",
	"问题":   "open",
}

var listMarker = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s+`)

// Parse 解析一份交接文件。缺「目标」和「当前状态」时认为不是交接文件。
func Parse(data []byte) (Doc, error) {
	var d Doc
	sections := map[string][]string{}
	cur := ""

	for _, raw := range strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
		line := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "## "):
			name := strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
			if key, ok := sectionAliases[name]; ok {
				cur = key
			} else {
				cur = ""
			}
			continue
		case strings.HasPrefix(trimmed, "# "):
			d.Title = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(trimmed, "# "), "交接："))
			cur = ""
			continue
		}
		if cur == "" {
			if k, v, ok := headerBullet(trimmed); ok {
				switch {
				case k == "仓库":
					d.Repo = v
				case k == "工作流":
					d.Workstream = v
				case k == "客户端":
					d.Client = v
				case k == "保存于":
					d.SavedAt = v
				case strings.HasPrefix(k, "分支"):
					d.Branch = v
				}
			}
			continue
		}
		sections[cur] = append(sections[cur], line)
	}

	d.Goal = paragraph(sections["goal"])
	d.State = paragraph(sections["state"])
	d.NextSteps = bullets(sections["next"])
	d.Files = bullets(sections["files"])
	d.Decisions = bullets(sections["decisions"])
	d.OpenQuestions = bullets(sections["open"])

	if d.Goal == "" && d.State == "" {
		return Doc{}, errors.New("不是交接文件：缺「## 目标」和「## 当前状态」")
	}
	if d.Repo == "" && d.Title == "" {
		return Doc{}, errors.New("不是交接文件：既没有「- 仓库：」也没有标题")
	}
	return d, nil
}

func headerBullet(line string) (key, value string, ok bool) {
	if !strings.HasPrefix(line, "- ") && !strings.HasPrefix(line, "* ") {
		return "", "", false
	}
	body := strings.TrimSpace(line[2:])
	i := strings.IndexAny(body, "：:")
	if i <= 0 {
		return "", "", false
	}
	sep := 1
	if strings.HasPrefix(body[i:], "：") {
		sep = len("：")
	}
	return strings.TrimSpace(body[:i]), strings.TrimSpace(body[i+sep:]), true
}

// paragraph 把一段正文压成文本：保留换行，去掉首尾空行与行尾空白。
func paragraph(lines []string) string {
	var out []string
	blank := 0
	for _, l := range lines {
		l = strings.TrimRight(l, " \t")
		if strings.TrimSpace(l) == "" {
			blank++
			if blank > 1 || len(out) == 0 {
				continue
			}
			out = append(out, "")
			continue
		}
		blank = 0
		out = append(out, strings.TrimSpace(l))
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// bullets 把列表段落拆成条目：去标记、去空行。
func bullets(lines []string) []string {
	var out []string
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t == "" || t == "-" || t == "*" {
			continue
		}
		t = listMarker.ReplaceAllString(t, "")
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		out = append(out, t)
	}
	return out
}
