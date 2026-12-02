package skills_test

import (
	"testing"

	"github.com/yujinping/handoff/internal/skillinstall"
	"github.com/yujinping/handoff/skills"
)

// 内置技能必须带版本号，否则安装时没法判断本地副本更新还是更旧。
func TestHandoffSkillHasVersion(t *testing.T) {
	data, err := skills.Files.ReadFile("handoff/SKILL.md")
	if err != nil {
		t.Fatalf("读内置技能: %v", err)
	}
	if v := skillinstall.Version(data); v == "" {
		t.Fatal("skills/handoff/SKILL.md 的 frontmatter 缺少 version")
	}
}
