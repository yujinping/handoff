// Package doctor 探测本机 handoff 的数据源与客户端配置，指出会分叉的地方。
//
// 它只读：不建库、不改配置、不联网。本地库不存在时如实报告，而不是顺手创建。
package doctor

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"text/tabwriter"
	"unicode/utf8"

	"github.com/yujinping/handoff/internal/buildinfo"
	"github.com/yujinping/handoff/internal/clientsync"
	gitrepo "github.com/yujinping/handoff/internal/repo"
	"github.com/yujinping/handoff/internal/store"
)

// 检查结果的级别。
const (
	LevelWarn = "warn"
	LevelNote = "note"
)

// 客户端配置里 handoff 条目的形态。
const (
	ModeUnset   = "unset"   // 文件存在，但没有 handoff 条目
	ModeRemote  = "remote"  // 远程 MCP（http/https URL）
	ModeLocal   = "local"   // 本地 stdio（handoff mcp）
	ModeUnknown = "unknown" // 提到 handoff，但认不出 URL 或命令
)

// Options 是 Collect 的输入。空字符串按默认值处理。
type Options struct {
	DBPath      string // 实际生效的数据库路径
	Server      string // 实际生效的远程服务地址，空表示本地模式
	Token       string // 已解析出的明文 token，可为空
	TokenSource string // token 从哪来，例如 --token / HANDOFF_TOKEN / ~/.handoff/token
	Repo        string // 显式指定的项目键；空表示从 Dir 推断
	Dir         string // 工作目录；空表示当前目录

	ConfigPath   string // 唯一配置文件的位置
	ConfigExists bool   // 配置文件是否存在
	ConfigMode   string // 配置文件里写的 mode（可能为空）
	ModeSource   string // 生效模式从哪来，例如 config / env HANDOFF_SERVER
}

// Report 是本机拓扑的完整快照，也是 --json 的输出结构。
type Report struct {
	Version  string    `json:"version"`
	Commit   string    `json:"commit"`
	Platform string    `json:"platform"`
	Token    Token     `json:"token"`
	Config   Config    `json:"config"`
	DB       DB        `json:"db"`
	Remote   Remote    `json:"remote"`
	Repo     Repo      `json:"repo"`
	Clients  []Client  `json:"clients"`
	Findings []Finding `json:"findings"`
}

// Token 只保留掩码，明文不落进报告。
type Token struct {
	Masked string `json:"masked,omitempty"`
	Source string `json:"source,omitempty"`
	raw    string
}

// Config 是固定位置配置文件的状态。
type Config struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
	Mode   string `json:"mode,omitempty"`
	Source string `json:"source,omitempty"`
}

// DB 是本地 SQLite 的状态。
type DB struct {
	Path   string      `json:"path"`
	Exists bool        `json:"exists"`
	Size   int64       `json:"size"`
	Stats  store.Stats `json:"stats"`
	Error  string      `json:"error,omitempty"`
}

// Remote 是远程服务的配置状态。
type Remote struct {
	URL string `json:"url,omitempty"`
}

// Repo 是当前目录对应的项目与本地降级文件。
type Repo struct {
	Key        string   `json:"key,omitempty"`
	Error      string   `json:"error,omitempty"`
	Pending    int      `json:"pending"`
	LocalDir   string   `json:"local_dir"`
	LocalFiles []string `json:"local_files,omitempty"`
}

// Client 是一个 MCP 客户端配置里的 handoff 条目。
type Client struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Mode   string `json:"mode"`
	Target string `json:"target,omitempty"`
	Token  string `json:"token,omitempty"`
	Error  string `json:"error,omitempty"`

	rawToken string
}

// Finding 是一条检查结论。
type Finding struct {
	Level string `json:"level"`
	Text  string `json:"text"`
}

// Mask 返回可安全打印的 token 片段。
func Mask(token string) string {
	if token == "" {
		return ""
	}
	return clientsync.Mask(token)
}

// Collect 采集本机状态并生成报告。网络与写操作一概不做。
func Collect(opts Options) Report {
	r := Report{
		Version:  buildinfo.Version,
		Commit:   buildinfo.Commit,
		Platform: runtime.GOOS + "/" + runtime.GOARCH,
		Token:    Token{Masked: Mask(opts.Token), Source: opts.TokenSource, raw: opts.Token},
	}
	if r.Version == "" {
		r.Version = "dev"
	}

	dir := opts.Dir
	if dir == "" {
		dir, _ = os.Getwd()
	}

	// 项目键：显式 --repo 优先，否则从工作目录的 origin 推断。
	if strings.TrimSpace(opts.Repo) != "" {
		if key, err := gitrepo.Normalize(opts.Repo); err != nil {
			r.Repo.Key = strings.TrimSpace(opts.Repo)
			r.Repo.Error = err.Error()
		} else {
			r.Repo.Key = key
		}
	} else if key, err := gitrepo.Detect(dir); err != nil {
		r.Repo.Error = err.Error()
	} else {
		r.Repo.Key = key
	}

	// 技能降级用的 .local/handoff/*.md：CLI 和 MCP 都不读，但要让人知道它存在。
	r.Repo.LocalDir = filepath.Join(dir, ".local", "handoff")
	if names, err := filepath.Glob(filepath.Join(r.Repo.LocalDir, "*.md")); err == nil {
		sort.Strings(names)
		for _, n := range names {
			r.Repo.LocalFiles = append(r.Repo.LocalFiles, filepath.Base(n))
		}
	}

	// 本地库。文件不存在就不打开：doctor 不应该顺手建库。
	r.DB.Path = opts.DBPath
	var st *store.Store
	if info, err := os.Stat(opts.DBPath); err != nil {
		if !os.IsNotExist(err) {
			r.DB.Error = err.Error()
		}
	} else if !info.Mode().IsRegular() {
		r.DB.Error = "不是普通文件"
	} else {
		r.DB.Exists = true
		r.DB.Size = info.Size()
		if s, err := store.Open(opts.DBPath); err != nil {
			r.DB.Error = err.Error()
		} else {
			st = s
		}
	}
	if st != nil {
		defer st.Close()
		ctx := context.Background()
		if s, err := st.Stats(ctx); err != nil {
			r.DB.Error = err.Error()
		} else {
			r.DB.Stats = s
		}
		if r.Repo.Key != "" && r.DB.Error == "" {
			if p, err := st.ProjectByKey(ctx, r.Repo.Key); err == nil {
				if items, err := st.ListPending(ctx, p.ID, 1000); err == nil {
					r.Repo.Pending = len(items)
				}
			}
		}
	}

	r.Config = Config{Path: opts.ConfigPath, Exists: opts.ConfigExists, Mode: opts.ConfigMode, Source: opts.ModeSource}
	r.Remote.URL = strings.TrimSpace(opts.Server)

	for _, t := range clientsync.Known() {
		data, err := os.ReadFile(t.Path)
		if err != nil {
			r.Clients = append(r.Clients, Client{Name: t.Name, Path: t.Path, Mode: ModeUnknown, Error: err.Error()})
			continue
		}
		r.Clients = append(r.Clients, parseClient(t.Name, t.Path, data))
	}

	r.Findings = evaluate(r)
	return r
}

// versionLine 是报告首行的版本串。
func (r Report) versionLine() string {
	if r.Commit == "" {
		return r.Version
	}
	return r.Version + " (" + r.Commit + ")"
}

// ModeLabel 返回给人看的客户端形态。
func (c Client) ModeLabel() string {
	switch c.Mode {
	case ModeRemote:
		return "remote"
	case ModeLocal:
		return "local(stdio)"
	case ModeUnknown:
		return "unknown"
	default:
		return "unset"
	}
}

// ExitCode 在存在 warn 级问题时返回 1。
func (r Report) ExitCode() int {
	for _, f := range r.Findings {
		if f.Level == LevelWarn {
			return 1
		}
	}
	return 0
}

var (
	// handoffKeyRe 命中配置文件里的 handoff 条目：JSON 的 "handoff": {...}、
	// YAML 映射键 handoff:、以及 DSH 的 serverName: handoff / id: mcp-handoff。
	handoffKeyRe = regexp.MustCompile(`(?m)(?:"handoff"\s*:|serverName:\s*handoff\b|(?:^|\n)\s*-?\s*(?:id|name):\s*handoff\b|(?:^|\n)\s*handoff\s*:\s*(?:\n|$))`)
	urlRe        = regexp.MustCompile(`https?://[^\s"',}]+`)
	tokenRe      = regexp.MustCompile(`hd_[A-Za-z0-9_-]+`)
	commandRe    = regexp.MustCompile(`(?m)(?:"command"\s*:\s*"[^"]*handoff|^\s*command\s*=\s*"[^"]*handoff)`)
)

// parseClient 从一个客户端配置文件里认出 handoff 条目。
// 配置可能是 JSON、JSONC（Zed 带注释）或 YAML，所以按文本找键，不按结构解析。
func parseClient(name, path string, data []byte) Client {
	c := Client{Name: name, Path: path, Mode: ModeUnset}
	text := string(data)

	loc := handoffKeyRe.FindStringIndex(text)
	if loc == nil {
		if strings.Contains(strings.ToLower(text), "handoff") {
			c.Mode = ModeUnknown
		}
		return c
	}

	win := window(text[loc[0]:], 800)
	if m := urlRe.FindString(win); m != "" {
		c.Mode = ModeRemote
		c.Target = strings.TrimRight(m, ".,;")
	} else if commandRe.MatchString(win) || strings.Contains(win, "mcp") {
		c.Mode = ModeLocal
		c.Target = "handoff mcp"
	} else {
		c.Mode = ModeUnknown
	}

	if m := tokenRe.FindString(text[loc[0]:]); m != "" {
		c.Token = Mask(m)
		c.rawToken = m
	}
	return c
}

// window 截取前缀且不切断 UTF-8 字符。
func window(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := s[:n]
	for len(cut) > 0 && !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut
}

// evaluate 把快照变成检查结论。warn 影响退出码，note 只是提醒。
func effectiveMode(r Report) string {
	if r.Remote.URL != "" {
		return "remote"
	}
	return "local"
}

func evaluate(r Report) []Finding {
	var out []Finding
	add := func(level, format string, a ...any) {
		out = append(out, Finding{Level: level, Text: fmt.Sprintf(format, a...)})
	}

	if !r.DB.Exists && r.DB.Error == "" {
		add(LevelNote, "本地库还不存在（%s）；只走远程时可以不建它。", r.DB.Path)
	}
	if r.DB.Error != "" {
		add(LevelWarn, "本地库打不开：%s", r.DB.Error)
	}
	if r.Remote.URL != "" && r.Token.raw == "" {
		add(LevelWarn, "配置了远程服务 %s，但找不到 token；CLI 会直接报错，先 handoff token sync。", r.Remote.URL)
	}

	remoteClients := 0
	for _, c := range r.Clients {
		if c.Mode == ModeRemote {
			remoteClients++
		}
	}

	if r.Remote.URL != "" && r.DB.Exists && r.DB.Stats.Pending > 0 {
		add(LevelWarn, "本地库还压着 %d 条待接手（%s），但 CLI 现在走远程 %s：这些交接任何客户端都看不到。跑 handoff migrate --from local --to remote 搬过去。", r.DB.Stats.Pending, r.DB.Path, r.Remote.URL)
	}
	if !r.Config.Exists {
		add(LevelNote, "还没有固定位置的配置文件（%s），现在靠 flag 和环境变量决定连哪儿；跑 handoff config init 定下来。", r.Config.Path)
	} else if r.Config.Mode != "" && r.Config.Mode != effectiveMode(r) {
		add(LevelWarn, "配置文件写的是 mode = %q，但实际生效的是 %s（%s）：环境变量或 flag 盖过了配置。", r.Config.Mode, effectiveMode(r), r.Config.Source)
	}
	if r.Remote.URL == "" && remoteClients > 0 {
		add(LevelWarn, "有 %d 个客户端连着远程服务，但本机没设 HANDOFF_SERVER：终端里 handoff list 读本地库，客户端读远程，两边不是一份数据。", remoteClients)
	}

	for _, c := range r.Clients {
		if c.Error != "" {
			add(LevelWarn, "读 %s 的配置失败：%s", c.Name, c.Error)
			continue
		}
		switch c.Mode {
		case ModeRemote:
			if c.rawToken == "" {
				add(LevelWarn, "%s 的 handoff 条目没有 token，远程会返回 401。", c.Name)
			} else if r.Token.raw != "" && c.rawToken != r.Token.raw {
				add(LevelWarn, "%s 用的 token（%s）与本机不一致，换 token 后没同步？跑 handoff token sync --check。", c.Name, c.Token)
			}
		case ModeUnknown:
			add(LevelNote, "%s 提到了 handoff，但没认出 URL 或启动命令，人工看一眼。", c.Name)
		}
	}
	if len(r.Clients) == 0 {
		add(LevelNote, "没探测到已安装的 MCP 客户端配置（zed / workbuddy / cursor / claude-desktop / DSH profile）。")
	}

	if len(r.Repo.LocalFiles) > 0 {
		add(LevelNote, "%s 下有 %d 个 .md（%s）：CLI 和 MCP 都不读，只有技能降级时由 AI 手工使用。", r.Repo.LocalDir, len(r.Repo.LocalFiles), strings.Join(r.Repo.LocalFiles, "、"))
	}
	if r.Repo.Error != "" {
		add(LevelNote, "推断不出当前仓库：%s；用 --repo 指定。", r.Repo.Error)
	}
	if r.Repo.Key != "" && r.Repo.Pending > 0 {
		add(LevelNote, "%s 在本机有 %d 条待接手。", r.Repo.Key, r.Repo.Pending)
	}
	return out
}

// Render 输出给人看的报告。
func (r Report) Render(w io.Writer) {
	fmt.Fprintf(w, "handoff doctor  %s\n\n", r.versionLine())

	fmt.Fprintln(w, "运行环境")
	fmt.Fprintf(w, "  平台      %s\n", r.Platform)
	if r.Token.Masked != "" {
		fmt.Fprintf(w, "  token     %s（%s）\n", r.Token.Masked, r.Token.Source)
	} else {
		fmt.Fprintf(w, "  token     未找到（--token / HANDOFF_TOKEN / %s）\n", "~/.handoff/token")
	}
	fmt.Fprintln(w)

	fmt.Fprintln(w, "数据源")
	state := "不存在"
	if r.Config.Exists {
		state = "存在"
	}
	mode := r.Config.Mode
	if mode == "" {
		mode = "-"
	}
	fmt.Fprintf(w, "  配置      %s（%s；mode = %s）\n", r.Config.Path, state, mode)
	switch {
	case r.DB.Exists:
		fmt.Fprintf(w, "  本地库    %s\n", r.DB.Path)
		fmt.Fprintf(w, "            %s\n", dbLine(r.DB))
	case r.DB.Error != "":
		fmt.Fprintf(w, "  本地库    %s（打不开：%s）\n", r.DB.Path, r.DB.Error)
	default:
		fmt.Fprintf(w, "  本地库    不存在（%s）\n", r.DB.Path)
	}
	if r.Remote.URL != "" {
		fmt.Fprintf(w, "  远程服务  %s\n", r.Remote.URL)
		fmt.Fprintf(w, "  生效模式  远程（CLI 走 REST，需要 token；%s）\n", sourceOr(r.Config.Source, "推断"))
	} else {
		fmt.Fprintf(w, "  远程服务  未配置（HANDOFF_SERVER 为空）\n")
		fmt.Fprintf(w, "  生效模式  本地（CLI 直连 SQLite；%s）\n", sourceOr(r.Config.Source, "默认"))
	}
	fmt.Fprintln(w)

	fmt.Fprintln(w, "当前目录")
	if r.Repo.Key != "" {
		fmt.Fprintf(w, "  仓库键    %s\n", r.Repo.Key)
		switch {
		case !r.DB.Exists:
			fmt.Fprintf(w, "  待接手    未知（没有本地库）\n")
		case r.DB.Error != "":
			fmt.Fprintf(w, "  待接手    未知（本地库打不开）\n")
		default:
			fmt.Fprintf(w, "  待接手    %d 条\n", r.Repo.Pending)
		}
	} else {
		fmt.Fprintf(w, "  仓库键    未识别（%s）\n", r.Repo.Error)
	}
	if len(r.Repo.LocalFiles) == 0 {
		fmt.Fprintf(w, "  .local    %s（无 .md）\n", r.Repo.LocalDir)
	} else {
		fmt.Fprintf(w, "  .local    %s（%d 个 .md，CLI 不读）\n", r.Repo.LocalDir, len(r.Repo.LocalFiles))
	}
	fmt.Fprintln(w)

	fmt.Fprintln(w, "MCP 客户端")
	if len(r.Clients) == 0 {
		fmt.Fprintln(w, "  （没有探测到配置文件）")
	} else {
		tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "  CLIENT\tMODE\tTARGET\tTOKEN")
		for _, c := range r.Clients {
			target := c.Target
			if target == "" {
				target = "-"
			}
			token := c.Token
			if token == "" {
				token = "-"
			}
			fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\n", c.Name, c.ModeLabel(), target, token)
		}
		_ = tw.Flush()
	}
	fmt.Fprintln(w)

	fmt.Fprintln(w, "检查")
	if len(r.Findings) == 0 {
		fmt.Fprintln(w, "  · 没发现问题。")
	}
	for _, f := range r.Findings {
		mark := "·"
		if f.Level == LevelWarn {
			mark = "!"
		}
		fmt.Fprintf(w, "  %s %s\n", mark, f.Text)
	}
}

// dbLine 是一行数据库规模摘要。
func dbLine(d DB) string {
	if d.Error != "" {
		return "统计失败：" + d.Error
	}
	return fmt.Sprintf("%d 个项目 · %d 条待接手 · %d 枚 token · %s",
		d.Stats.Projects, d.Stats.Pending, d.Stats.Tokens, humanSize(d.Size))
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

func sourceOr(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}
