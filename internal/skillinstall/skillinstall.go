// Package skillinstall 把二进制内置的 skill 安装到本机各 AI 客户端的技能目录。
//
// 与 clientsync 的取舍一致：只挑本机确实装了客户端的目录，没装的直接略过，
// 不替用户创建一堆空目录。技能的唯一源在仓库 skills/ 下，构建时 embed 进二进制，
// 所以升级 handoff 之后重跑一次安装，副本就跟着更新。
package skillinstall

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// SkillFile 是技能目录的入口文件，也是判断「这里是不是一个技能」的依据。
const SkillFile = "SKILL.md"

// State 描述单个目标的安装结果。
type State int

const (
	// Installed 表示目标里原本没有，已新装。
	Installed State = iota
	// Updated 表示目标里已有但内容有差异，已覆盖。
	Updated
	// Unchanged 表示目标里已经是最新内容。
	Unchanged
	// NotFound 表示 check 模式下目标里没有这个技能。
	NotFound
	// CheckOK 表示 check 模式下内容一致。
	CheckOK
	// CheckDiff 表示 check 模式下内容有差异。
	CheckDiff
	// Failed 表示读写失败，原因在 Result.Err。
	Failed
)

func (s State) String() string {
	switch s {
	case Installed:
		return "新安装"
	case Updated:
		return "已更新"
	case Unchanged:
		return "已是最新"
	case NotFound:
		return "未安装"
	case CheckOK:
		return "一致"
	case CheckDiff:
		return "不一致"
	case Failed:
		return "写入失败"
	}
	return "未知"
}

// OK 表示这个结果不需要用户再做什么。
func (s State) OK() bool {
	return s == Installed || s == Updated || s == Unchanged || s == CheckOK
}

// Target 是一个 AI 客户端的技能根目录，技能写到 <Path>/<skill>/ 下。
type Target struct {
	Name string // 客户端名，只用于展示
	Path string // 技能根目录，例如 ~/.agents/skills
}

// Result 是单个目标的安装结果。
type Result struct {
	Target
	State State
	// Files 是实际写入或比对的文件数。
	Files int
	Err   error
}

// Known 返回本机已装客户端的技能根目录。
//
// ~/.agents/skills 是 DSH、Zed、WorkBuddy 共用的通用位置；其余按客户端各自的
// home 目录判断。一个都没检测到时退到通用位置，让命令装完就能被读技能的工具发现。
func Known() []Target {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	candidates := []Target{
		{Name: "agents", Path: filepath.Join(home, ".agents", "skills")},
		{Name: "claude", Path: filepath.Join(home, ".claude", "skills")},
		{Name: "codex", Path: filepath.Join(home, ".codex", "skills")},
		{Name: "workbuddy", Path: filepath.Join(home, ".workbuddy", "skills")},
	}
	// DSH 还认 DSH_AGENTS_HOME，和默认的 ~/.agents 可能不是同一个目录。
	if dshHome := strings.TrimSpace(os.Getenv("DSH_AGENTS_HOME")); dshHome != "" {
		candidates = append(candidates, Target{Name: "dsh", Path: filepath.Join(expandHome(dshHome), "skills")})
	}

	seen := make(map[string]bool, len(candidates))
	var out []Target
	for _, t := range candidates {
		key := filepath.Clean(t.Path)
		if seen[key] || !isDir(filepath.Dir(key)) {
			continue
		}
		seen[key] = true
		out = append(out, t)
	}
	if len(out) == 0 {
		out = append(out, Target{Name: "agents", Path: filepath.Join(home, ".agents", "skills")})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Install 把 src 里 <skill>/ 目录下的文件写到每个目标的 <Path>/<skill>/。
// check 为 true 时只比对，不落盘。
func Install(src fs.FS, skill string, targets []Target, check bool) ([]Result, error) {
	if err := validateSkill(skill); err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, errors.New("skillinstall: 没有安装目标")
	}
	if _, err := fs.Stat(src, path.Join(skill, SkillFile)); err != nil {
		return nil, fmt.Errorf("skillinstall: 内置技能 %q 缺少 %s: %w", skill, SkillFile, err)
	}

	results := make([]Result, 0, len(targets))
	for _, t := range targets {
		results = append(results, installOne(src, skill, t, check))
	}
	return results, nil
}

func installOne(src fs.FS, skill string, t Target, check bool) Result {
	res := Result{Target: t}
	destRoot := filepath.Join(t.Path, skill)

	existed := isFile(filepath.Join(destRoot, SkillFile))
	var changed, same int

	err := fs.WalkDir(src, skill, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(filepath.FromSlash(skill), filepath.FromSlash(p))
		if err != nil {
			return err
		}
		dest := filepath.Join(destRoot, rel)

		data, err := fs.ReadFile(src, p)
		if err != nil {
			return err
		}
		old, readErr := os.ReadFile(dest)
		exists := readErr == nil
		if readErr != nil && !errors.Is(readErr, fs.ErrNotExist) {
			return readErr
		}
		if exists && bytes.Equal(old, data) {
			same++
			return nil
		}
		if check {
			changed++
			return nil
		}
		if err := writeAtomic(dest, data); err != nil {
			return err
		}
		changed++
		return nil
	})
	if err != nil {
		res.State = Failed
		res.Err = err
		return res
	}

	res.Files = changed + same
	if !check {
		switch {
		case changed == 0:
			res.State = Unchanged
		case existed:
			res.State = Updated
		default:
			res.State = Installed
		}
		return res
	}
	switch {
	case changed == 0:
		res.State = CheckOK
	case same == 0 && !existed:
		res.State = NotFound
	default:
		res.State = CheckDiff
	}
	return res
}

// writeAtomic 先写同目录临时文件再 rename，避免中途失败留下半个技能。
// 目标文件是软链时写到真实文件上，保留软链（stow 之类部署方式不会被改成普通文件）。
func writeAtomic(dest string, data []byte) error {
	real := dest
	if info, err := os.Lstat(dest); err == nil && info.Mode()&os.ModeSymlink != 0 {
		resolved, err := filepath.EvalSymlinks(dest)
		if err != nil {
			return fmt.Errorf("skillinstall: 解析软链 %s: %w", dest, err)
		}
		real = resolved
	}
	dir := filepath.Dir(real)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("skillinstall: 创建目录 %s: %w", dir, err)
	}
	f, err := os.CreateTemp(dir, ".handoff-skill-*")
	if err != nil {
		return fmt.Errorf("skillinstall: 创建临时文件: %w", err)
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return fmt.Errorf("skillinstall: 写临时文件: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("skillinstall: 关闭临时文件: %w", err)
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		return fmt.Errorf("skillinstall: 设置权限: %w", err)
	}
	if err := os.Rename(tmp, real); err != nil {
		return fmt.Errorf("skillinstall: 替换文件: %w", err)
	}
	return nil
}

// validateSkill 只接受单层目录名，避免把文件写到 <Path> 之外。
func validateSkill(skill string) error {
	if skill == "" || skill == "." || skill == ".." {
		return fmt.Errorf("skillinstall: 非法技能名 %q", skill)
	}
	if strings.ContainsAny(skill, `/\`) || skill != filepath.Base(skill) {
		return fmt.Errorf("skillinstall: 技能名不能带路径分隔符: %q", skill)
	}
	return nil
}

func expandHome(p string) string {
	if !strings.HasPrefix(p, "~/") {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	return filepath.Join(home, p[2:])
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func isFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}
