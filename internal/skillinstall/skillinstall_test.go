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
	results, err := Install(testSkills("v1"), "handoff", []Target{{Name: "agents", Path: root}}, Options{})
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
	if _, err := Install(testSkills("v1"), "handoff", targets, Options{}); err != nil {
		t.Fatal(err)
	}
	results, err := Install(testSkills("v1"), "handoff", targets, Options{})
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
	if _, err := Install(testSkills("v1"), "handoff", targets, Options{}); err != nil {
		t.Fatal(err)
	}
	results, err := Install(testSkills("v2"), "handoff", targets, Options{})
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
	if _, err := Install(testSkills("v1"), "handoff", []Target{{Name: "agents", Path: root}}, Options{}); err != nil {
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
	results, err := Install(testSkills("v2"), "handoff", []Target{{Name: "agents", Path: root}}, Options{})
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

	results, err := Install(testSkills("v1"), "handoff", targets, Options{Check: true})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].State != NotFound {
		t.Fatalf("未安装应为 NotFound，实际 %s", results[0].State)
	}
	if _, err := os.Stat(filepath.Join(root, "handoff", SkillFile)); !os.IsNotExist(err) {
		t.Fatalf("check 不应写文件：%v", err)
	}

	if _, err := Install(testSkills("v1"), "handoff", targets, Options{}); err != nil {
		t.Fatal(err)
	}
	results, err = Install(testSkills("v1"), "handoff", targets, Options{Check: true})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].State != CheckOK {
		t.Fatalf("应一致，实际 %s", results[0].State)
	}
	results, err = Install(testSkills("v2"), "handoff", targets, Options{Check: true})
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
		if _, err := Install(testSkills("v1"), name, []Target{{Name: "agents", Path: root}}, Options{}); err == nil {
			t.Fatalf("技能名 %q 应被拒绝", name)
		}
	}
}

// 内置技能缺少 SKILL.md 时直接报错，不写半个目录。
func TestInstallRequiresSkillFile(t *testing.T) {
	root := t.TempDir()
	src := fstest.MapFS{"handoff/other.md": {Data: []byte("x")}}
	if _, err := Install(src, "handoff", []Target{{Name: "agents", Path: root}}, Options{}); err == nil {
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

// versioned 造一份带版本号的技能入口文件。
func versioned(version, body string) string {
	return "---\nname: handoff\nversion: " + version + "\n---\n\n" + body
}

// 版本号从 frontmatter 读，支持引号、metadata 嵌套和 CRLF。
func TestVersion(t *testing.T) {
	cases := []struct {
		name string
		data string
		want string
	}{
		{"顶层", "---\nname: handoff\nversion: 0.2.9\n---\n", "0.2.9"},
		{"引号", "---\nversion: \"0.10.0\"\n---\n", "0.10.0"},
		{"metadata 嵌套", "---\nmetadata:\n  version: 0.3.0\n  author: x\n---\n", "0.3.0"},
		{"metadata 后回到顶层", "---\nmetadata:\n  author: x\nversion: 1.0.0\n---\n", "1.0.0"},
		{"没有版本号", "---\nname: handoff\n---\n", ""},
		{"没有 frontmatter", "# 正文\nversion: 1.2.3\n", ""},
		{"正文里的 version 不算", "---\nname: handoff\n---\nversion: 9.9.9\n", ""},
		{"CRLF", "---\r\nname: handoff\r\nversion: 0.2.9\r\n---\r\n", "0.2.9"},
	}
	for _, c := range cases {
		if got := Version([]byte(c.data)); got != c.want {
			t.Errorf("%s: Version = %q，想要 %q", c.name, got, c.want)
		}
	}
}

// 版本比较按点分数字，前缀 v 和预发布后缀不影响大小。
func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.2.8", "0.2.9", -1},
		{"0.2.9", "0.2.9", 0},
		{"v0.10.0", "0.9.9", 1},
		{"1.0", "1.0.0", 0},
		{"1.0.0-beta", "1.0.0", 0},
		{"0.2.10", "0.2.9", 1},
	}
	for _, c := range cases {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("compareVersions(%q, %q) = %d，想要 %d", c.a, c.b, got, c.want)
		}
	}
}

// 本地副本版本更高时跳过，不把手工升级过的技能降级。
func TestInstallSkipsLocalNewer(t *testing.T) {
	root := t.TempDir()
	targets := []Target{{Name: "agents", Path: root}}
	if _, err := Install(testSkills(versioned("0.3.0", "本地新版")), "handoff", targets, Options{}); err != nil {
		t.Fatal(err)
	}
	results, err := Install(testSkills(versioned("0.2.9", "内置旧版")), "handoff", targets, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].State != LocalNewer {
		t.Fatalf("应跳过，实际 %s", results[0].State)
	}
	if got := readFile(t, filepath.Join(root, "handoff", SkillFile)); got != versioned("0.3.0", "本地新版") {
		t.Fatalf("本地新版被覆盖：%q", got)
	}
}

// --force 时即使本地版本更高也覆盖。
func TestInstallForceOverridesLocalNewer(t *testing.T) {
	root := t.TempDir()
	targets := []Target{{Name: "agents", Path: root}}
	if _, err := Install(testSkills(versioned("0.3.0", "本地新版")), "handoff", targets, Options{}); err != nil {
		t.Fatal(err)
	}
	results, err := Install(testSkills(versioned("0.2.9", "内置旧版")), "handoff", targets, Options{Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].State != Updated {
		t.Fatalf("强制安装应更新，实际 %s", results[0].State)
	}
	if got := readFile(t, filepath.Join(root, "handoff", SkillFile)); got != versioned("0.2.9", "内置旧版") {
		t.Fatalf("强制安装后内容不对：%q", got)
	}
}

// 本地版本更低时照常升级。
func TestInstallUpgradesOlderVersion(t *testing.T) {
	root := t.TempDir()
	targets := []Target{{Name: "agents", Path: root}}
	if _, err := Install(testSkills(versioned("0.2.8", "旧")), "handoff", targets, Options{}); err != nil {
		t.Fatal(err)
	}
	results, err := Install(testSkills(versioned("0.2.9", "新")), "handoff", targets, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].State != Updated {
		t.Fatalf("应升级，实际 %s", results[0].State)
	}
	if got := readFile(t, filepath.Join(root, "handoff", SkillFile)); got != versioned("0.2.9", "新") {
		t.Fatalf("内容没升级：%q", got)
	}
}

// 还没版本号的老副本按更旧处理，照常升级并补上版本号。
func TestInstallLegacyCopyWithoutVersion(t *testing.T) {
	root := t.TempDir()
	targets := []Target{{Name: "agents", Path: root}}
	if _, err := Install(testSkills("---\nname: handoff\n---\n\n老副本"), "handoff", targets, Options{}); err != nil {
		t.Fatal(err)
	}
	results, err := Install(testSkills(versioned("0.2.9", "新")), "handoff", targets, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].State != Updated {
		t.Fatalf("老副本应升级，实际 %s", results[0].State)
	}
	if got := Version([]byte(readFile(t, filepath.Join(root, "handoff", SkillFile)))); got != "0.2.9" {
		t.Fatalf("升级后应带版本号，实际 %q", got)
	}
}

// check 模式下本地版本更高算「无需处理」，不算不一致。
func TestCheckLocalNewer(t *testing.T) {
	root := t.TempDir()
	targets := []Target{{Name: "agents", Path: root}}
	if _, err := Install(testSkills(versioned("0.3.0", "本地新版")), "handoff", targets, Options{}); err != nil {
		t.Fatal(err)
	}
	results, err := Install(testSkills(versioned("0.2.9", "内置")), "handoff", targets, Options{Check: true})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].State != LocalNewer || !results[0].State.OK() {
		t.Fatalf("应报本地版本更高且 OK，实际 %s OK=%v", results[0].State, results[0].State.OK())
	}
	if got := readFile(t, filepath.Join(root, "handoff", SkillFile)); got != versioned("0.3.0", "本地新版") {
		t.Fatalf("check 不应写文件：%q", got)
	}
}
