package skillinstall

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func testSkills(content string) fstest.MapFS {
	return fstest.MapFS{
		"handoff/SKILL.md": {Data: []byte(content)},
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("读 %s: %v", p, err)
	}
	return string(data)
}

// 目标里没有技能时新装，权限固定 0644。
func TestInstallFresh(t *testing.T) {
	root := t.TempDir()
	results, err := Install(testSkills("v1"), "handoff", []Target{{Name: "agents", Path: root}}, false)
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if len(results) != 1 || results[0].State != Installed {
		t.Fatalf("应新装，实际 %+v", results)
	}
	dest := filepath.Join(root, "handoff", SkillFile)
	if got := readFile(t, dest); got != "v1" {
		t.Fatalf("内容不对：%q", got)
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o644 {
		t.Fatalf("权限应为 0644，实际 %o", perm)
	}
}

// 内容相同不重复写，报告已是最新。
func TestInstallUnchanged(t *testing.T) {
	root := t.TempDir()
	targets := []Target{{Name: "agents", Path: root}}
	if _, err := Install(testSkills("v1"), "handoff", targets, false); err != nil {
		t.Fatal(err)
	}
	results, err := Install(testSkills("v1"), "handoff", targets, false)
	if err != nil {
		t.Fatal(err)
	}
	if results[0].State != Unchanged {
		t.Fatalf("应已是最新，实际 %s", results[0].State)
	}
}

// 内容变了就覆盖，技能升级靠这一条。
func TestInstallUpdates(t *testing.T) {
	root := t.TempDir()
	targets := []Target{{Name: "agents", Path: root}}
	if _, err := Install(testSkills("v1"), "handoff", targets, false); err != nil {
		t.Fatal(err)
	}
	results, err := Install(testSkills("v2"), "handoff", targets, false)
	if err != nil {
		t.Fatal(err)
	}
	if results[0].State != Updated {
		t.Fatalf("应更新，实际 %s", results[0].State)
	}
	if got := readFile(t, filepath.Join(root, "handoff", SkillFile)); got != "v2" {
		t.Fatalf("内容没更新：%q", got)
	}
}

// 安装只覆盖自己的文件，技能目录里其他文件不动。
func TestInstallKeepsSiblingFiles(t *testing.T) {
	root := t.TempDir()
	destDir := filepath.Join(root, "handoff")
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(destDir, "notes.md")
	if err := os.WriteFile(extra, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(testSkills("v1"), "handoff", []Target{{Name: "agents", Path: root}}, false); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, extra); got != "keep" {
		t.Fatalf("旁路文件被改动：%q", got)
	}
}

// 软链的技能文件写到真实文件上，软链本身保留。
func TestInstallFollowsSymlink(t *testing.T) {
	root := t.TempDir()
	realDir := t.TempDir()
	destDir := filepath.Join(root, "handoff")
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(realDir, "SKILL.md")
	if err := os.WriteFile(real, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(destDir, SkillFile)
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("本机不支持软链: %v", err)
	}
	results, err := Install(testSkills("v2"), "handoff", []Target{{Name: "agents", Path: root}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if results[0].State != Updated {
		t.Fatalf("应更新，实际 %s", results[0].State)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("软链应保留，实际 %v %v", info, err)
	}
	if got := readFile(t, real); got != "v2" {
		t.Fatalf("真实文件没更新：%q", got)
	}
}

// check 模式不落盘，分别报告一致、不一致、未安装。
func TestInstallCheck(t *testing.T) {
	root := t.TempDir()
	targets := []Target{{Name: "agents", Path: root}}

	results, err := Install(testSkills("v1"), "handoff", targets, true)
	if err != nil {
		t.Fatal(err)
	}
	if results[0].State != NotFound {
		t.Fatalf("未安装应为 NotFound，实际 %s", results[0].State)
	}
	if _, err := os.Stat(filepath.Join(root, "handoff", SkillFile)); !os.IsNotExist(err) {
		t.Fatalf("check 不应写文件：%v", err)
	}

	if _, err := Install(testSkills("v1"), "handoff", targets, false); err != nil {
		t.Fatal(err)
	}
	results, err = Install(testSkills("v1"), "handoff", targets, true)
	if err != nil {
		t.Fatal(err)
	}
	if results[0].State != CheckOK {
		t.Fatalf("应一致，实际 %s", results[0].State)
	}
	results, err = Install(testSkills("v2"), "handoff", targets, true)
	if err != nil {
		t.Fatal(err)
	}
	if results[0].State != CheckDiff {
		t.Fatalf("应不一致，实际 %s", results[0].State)
	}
	if got := readFile(t, filepath.Join(root, "handoff", SkillFile)); got != "v1" {
		t.Fatalf("check 不应改内容：%q", got)
	}
}

// 技能名不能带路径，避免写到目标根目录之外。
func TestInstallRejectsBadSkillName(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"", ".", "..", "a/b", `a\b`} {
		if _, err := Install(testSkills("v1"), name, []Target{{Name: "agents", Path: root}}, false); err == nil {
			t.Fatalf("技能名 %q 应被拒绝", name)
		}
	}
}

// 内置技能缺少 SKILL.md 时直接报错，不写半个目录。
func TestInstallRequiresSkillFile(t *testing.T) {
	root := t.TempDir()
	src := fstest.MapFS{"handoff/other.md": {Data: []byte("x")}}
	if _, err := Install(src, "handoff", []Target{{Name: "agents", Path: root}}, false); err == nil {
		t.Fatal("缺少 SKILL.md 时应报错")
	}
}

// 自动探测只返回本机确实存在的客户端目录；一个都没有时退到通用位置。
func TestKnown(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DSH_AGENTS_HOME", "")

	if got := Known(); len(got) != 1 || got[0].Path != filepath.Join(home, ".agents", "skills") {
		t.Fatalf("没有客户端时应退到 ~/.agents/skills，实际 %+v", got)
	}

	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := Known()
	if len(got) != 2 {
		t.Fatalf("应探测到 claude 与 agents，实际 %+v", got)
	}
	if got[0].Name != "agents" || got[1].Name != "claude" {
		t.Fatalf("目标顺序不对：%+v", got)
	}
}

// DSH_AGENTS_HOME 指向别的目录时一并安装，且与默认位置去重。
func TestKnownDSHHome(t *testing.T) {
	home := t.TempDir()
	dshHome := filepath.Join(t.TempDir(), "dsh-agents")
	t.Setenv("HOME", home)
	t.Setenv("DSH_AGENTS_HOME", dshHome)
	for _, d := range []string{dshHome, filepath.Join(home, ".agents")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got := Known()
	if len(got) != 2 {
		t.Fatalf("应有 dsh 与 agents 两个目标，实际 %+v", got)
	}
	t.Setenv("DSH_AGENTS_HOME", filepath.Join(home, ".agents"))
	if got := Known(); len(got) != 1 {
		t.Fatalf("与 ~/.agents 重复时应去重，实际 %+v", got)
	}
}
