package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yujinping/handoff/skills"
)

// --dir 指到临时目录时不碰用户目录，装完内容与二进制内置的一致。
func TestSkillInstallDir(t *testing.T) {
	dir := t.TempDir()
	if code := cmdSkillInstall([]string{"--dir", dir}); code != 0 {
		t.Fatalf("安装应成功，退出码 %d", code)
	}

	dest := filepath.Join(dir, "handoff", "SKILL.md")
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("读安装后的技能: %v", err)
	}
	want, err := skills.Files.ReadFile("handoff/SKILL.md")
	if err != nil {
		t.Fatalf("读内置技能: %v", err)
	}
	if string(got) != string(want) {
		t.Fatal("安装的 SKILL.md 与内置内容不一致")
	}

	if code := cmdSkillInstall([]string{"--dir", dir, "--check"}); code != 0 {
		t.Fatalf("刚装完 --check 应一致，退出码 %d", code)
	}

	if err := os.WriteFile(dest, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := cmdSkillInstall([]string{"--dir", dir, "--check"}); code != 1 {
		t.Fatalf("内容不一致时 --check 应返回 1，实际 %d", code)
	}
	if code := cmdSkillInstall([]string{"--dir", dir}); code != 0 {
		t.Fatalf("重新安装应成功，退出码 %d", code)
	}
	if code := cmdSkillInstall([]string{"--dir", dir, "--check"}); code != 0 {
		t.Fatalf("重装后 --check 应一致，退出码 %d", code)
	}
}

// 未知子命令按用法错误处理。
func TestSkillUnknownSubcommand(t *testing.T) {
	if code := cmdSkill([]string{"bogus"}); code != 2 {
		t.Fatalf("未知子命令应返回 2，实际 %d", code)
	}
	if code := cmdSkill(nil); code != 2 {
		t.Fatalf("缺子命令应返回 2，实际 %d", code)
	}
}
