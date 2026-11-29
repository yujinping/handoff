package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/yujinping/handoff/internal/config"
)

// source 是一个生效值及其出处，用来解释「为什么现在连的是这个库」。
type source struct {
	Value  string `json:"value"`
	Source string `json:"source"`
}

// settings 是本进程实际生效的配置快照。
type settings struct {
	ConfigPath   string `json:"config_path"`
	ConfigExists bool   `json:"config_exists"`
	Mode         source `json:"mode"`
	ModeSource   string `json:"mode_source"`
	Effective    string `json:"effective"` // local 或 remote
	Server       source `json:"server"`
	DB           source `json:"db"`
	TokenFile    source `json:"token_file"`
}

// resolveSettings 汇总 flag、环境变量与配置文件，并标明每一层的来源。
func resolveSettings(fs *flag.FlagSet, c *common) settings {
	set := map[string]bool{}
	if fs != nil {
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	}
	s := settings{ConfigPath: config.Path()}
	if _, err := os.Stat(s.ConfigPath); err == nil {
		s.ConfigExists = true
	}
	if set["db"] {
		s.DB = source{c.db, "flag --db"}
	} else {
		v, src := config.LookupDB()
		s.DB = source{v, src}
	}
	if set["server"] {
		s.Server = source{c.server, "flag --server"}
	} else {
		v, src := config.LookupServer()
		s.Server = source{v, src}
	}
	v, src := config.LookupTokenFile()
	s.TokenFile = source{v, src}

	mode, msrc := config.LookupMode()
	if set["mode"] {
		mode, msrc = c.mode, "flag --mode"
	}
	s.Mode = source{mode, msrc}
	s.ModeSource = msrc
	if set["mode"] {
		s.Effective = mode
	} else if s.Server.Value != "" {
		s.Effective = "remote"
	} else {
		s.Effective = "local"
	}
	if s.Effective != mode {
		s.ModeSource = fmt.Sprintf("%s；但 server 非空，实际走 remote", msrc)
	}
	return s
}

// explain 说明当前为什么是这个模式。
func (s settings) explain() string {
	switch {
	case s.Effective == "remote":
		return fmt.Sprintf("远程 %s（来源：%s）", s.Server.Value, s.Server.Source)
	case s.ConfigExists && s.Mode.Value == "local":
		return "本地库（config 声明 mode = local）"
	default:
		return "本地库（没配置远程服务）"
	}
}

func cmdConfig(args []string) int {
	var c common
	var asJSON, force bool
	fs := newFlagSet("config")
	c.register(fs)
	fs.BoolVar(&asJSON, "json", false, "输出 JSON")
	fs.BoolVar(&force, "force", false, "init 时覆盖已有文件")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	sub := ""
	if fs.NArg() > 0 {
		sub = fs.Arg(0)
	}

	switch sub {
	case "", "show":
		s := resolveSettings(fs, &c)
		if asJSON {
			return printJSON(s)
		}
		renderSettings(s)
		return 0
	case "path":
		fmt.Println(config.Path())
		return 0
	case "init":
		return initConfig(force)
	default:
		fmt.Fprintf(os.Stderr, "handoff config: 未知子命令 %q（可用：show、init、path）\n", sub)
		return 2
	}
}

func initConfig(force bool) int {
	path := config.Path()
	if _, err := os.Stat(path); err == nil && !force {
		return fail("%s 已存在；要覆盖加 --force", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fail("%v", err)
	}
	if err := os.WriteFile(path, []byte(config.Template), 0o600); err != nil {
		return fail("%v", err)
	}
	fmt.Printf("已写入 %s\n\n下一步：把 mode 改成 local 或 remote，远程模式再填 server。\n", path)
	return 0
}

func renderSettings(s settings) {
	state := "不存在"
	if s.ConfigExists {
		state = "存在"
	}
	fmt.Printf("配置文件  %s（%s）\n\n", s.ConfigPath, state)
	fmt.Printf("  模式    %s\t（%s）\n", s.Mode.Value, s.ModeSource)
	fmt.Printf("  生效    %s\t（%s）\n", s.Effective, s.explain())
	fmt.Printf("  server  %s\t（%s）\n", dash(s.Server.Value), s.Server.Source)
	fmt.Printf("  本地库  %s\t（%s）\n", s.DB.Value, s.DB.Source)
	fmt.Printf("  token   %s\t（%s）\n", s.TokenFile.Value, s.TokenFile.Source)
	if s.Effective == "remote" {
		fmt.Printf("\n本地库当前未启用；要搬过去用 handoff migrate --from local --to remote。\n")
	}
	if s.Server.Source == "env HANDOFF_SERVER" || s.DB.Source == "env HANDOFF_DB" {
		fmt.Printf("\n注意：环境变量正在覆盖配置文件。长期使用请把 export 从 shell 配置里删掉。\n")
	}
}

// configJSON 只用于测试与调试时的稳定输出。
func configJSON(fs *flag.FlagSet, c *common) ([]byte, error) {
	return json.Marshal(resolveSettings(fs, c))
}
