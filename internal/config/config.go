// Package config 解析路径、远程地址与配置文件。
//
// 优先级：命令行 flag > 环境变量 > ~/.handoff/config.toml > 内置默认值。
// 配置文件只有一个，位置固定；它不随目录变化，也不按项目分叉。
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// File 是 ~/.handoff/config.toml 的内容。
//
// 这是 TOML 的一个很小的子集：key = "value"，支持 # 注释与单/双引号。
type File struct {
	// Mode 显式声明用哪个源：local 或 remote。空表示按 server 是否配置推断。
	Mode string
	// Server 远程服务地址，例如 https://handoff.example.com（不带 /mcp）。
	Server string
	// DB 本地 SQLite 路径，仅 local 模式使用。
	DB string
	// TokenFile 存放 token 明文的文件。
	TokenFile string
}

// Path 返回配置文件的固定位置。
func Path() string {
	if v := strings.TrimSpace(os.Getenv("HANDOFF_CONFIG")); v != "" {
		return expand(v)
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "config.toml"
	}
	return filepath.Join(home, ".handoff", "config.toml")
}

// Load 读取配置文件。文件不存在时返回零值与 nil：没配置就是没配置，不是错误。
func Load() (File, error) {
	data, err := os.ReadFile(Path())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return File{}, nil
		}
		return File{}, err
	}
	return parse(data)
}

func parse(data []byte) (File, error) {
	var f File
	text := strings.TrimPrefix(string(data), "\ufeff")
	for i, raw := range strings.Split(text, "\n") {
		n := i + 1
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		eq := strings.Index(line, "=")
		if eq < 0 {
			return f, fmt.Errorf("%s 第 %d 行：应为 key = value，实际是 %q", Path(), n, line)
		}
		key := strings.ToLower(strings.TrimSpace(line[:eq]))
		val, err := parseValue(strings.TrimSpace(line[eq+1:]))
		if err != nil {
			return f, fmt.Errorf("%s 第 %d 行：%w", Path(), n, err)
		}
		switch key {
		case "mode":
			f.Mode = strings.ToLower(val)
		case "server":
			f.Server = strings.TrimSpace(val)
		case "db":
			f.DB = strings.TrimSpace(val)
		case "token_file":
			f.TokenFile = strings.TrimSpace(val)
		default:
			return f, fmt.Errorf("%s 第 %d 行：未知配置项 %q（可用：mode、server、db、token_file）", Path(), n, key)
		}
	}
	if f.Mode != "" && f.Mode != "local" && f.Mode != "remote" {
		return f, fmt.Errorf("%s：mode 只能是 local 或 remote，实际是 %q", Path(), f.Mode)
	}
	return f, nil
}

func parseValue(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	switch s[0] {
	case '"':
		end := -1
		for i := 1; i < len(s); i++ {
			if s[i] == '\\' {
				i++
				continue
			}
			if s[i] == '"' {
				end = i
				break
			}
		}
		if end < 0 {
			return "", errors.New("双引号没有闭合")
		}
		if rest := strings.TrimSpace(s[end+1:]); rest != "" && !strings.HasPrefix(rest, "#") {
			return "", fmt.Errorf("引号后有多余内容 %q", rest)
		}
		v, err := strconv.Unquote(s[:end+1])
		if err != nil {
			return "", fmt.Errorf("字符串转义有误：%w", err)
		}
		return v, nil
	case '\'':
		end := strings.IndexByte(s[1:], '\'')
		if end < 0 {
			return "", errors.New("单引号没有闭合")
		}
		if rest := strings.TrimSpace(s[end+2:]); rest != "" && !strings.HasPrefix(rest, "#") {
			return "", fmt.Errorf("引号后有多余内容 %q", rest)
		}
		return s[1 : end+1], nil
	}
	if i := strings.IndexByte(s, '#'); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	return s, nil
}

// LookupMode 返回生效模式与来源：local 或 remote。
func LookupMode() (string, string) {
	f, _ := Load()
	if f.Mode != "" {
		return f.Mode, "config"
	}
	if v, src := LookupServer(); v != "" {
		if src == "env HANDOFF_SERVER" {
			return "remote", "推断（环境变量 HANDOFF_SERVER）"
		}
		return "remote", "推断（配置里有 server）"
	}
	return "local", "推断（没配 server）"
}

// Mode 只返回生效模式。
func Mode() string {
	m, _ := LookupMode()
	return m
}

// LookupServer 返回远程服务地址与来源，空表示本地模式。
func LookupServer() (string, string) {
	if v := strings.TrimSpace(os.Getenv("HANDOFF_SERVER")); v != "" {
		return v, "env HANDOFF_SERVER"
	}
	f, _ := Load()
	if f.Server != "" {
		return f.Server, "config"
	}
	return "", "未设置"
}

// LookupDB 返回数据库路径与来源。
func LookupDB() (string, string) {
	if v := strings.TrimSpace(os.Getenv("HANDOFF_DB")); v != "" {
		return expand(v), "env HANDOFF_DB"
	}
	f, _ := Load()
	if f.DB != "" {
		return expand(f.DB), "config"
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "handoff.db", "默认"
	}
	return filepath.Join(home, ".handoff", "handoff.db"), "默认"
}

// LookupTokenFile 返回 token 文件路径与来源。
func LookupTokenFile() (string, string) {
	if v := strings.TrimSpace(os.Getenv("HANDOFF_TOKEN_FILE")); v != "" {
		return expand(v), "env HANDOFF_TOKEN_FILE"
	}
	f, _ := Load()
	if f.TokenFile != "" {
		return expand(f.TokenFile), "config"
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "token", "默认"
	}
	return filepath.Join(home, ".handoff", "token"), "默认"
}

// DefaultDB 返回数据库默认路径（flag 未显式指定时使用）。
func DefaultDB() string {
	v, _ := LookupDB()
	return v
}

// DefaultServer 返回远程服务地址，空表示本地模式。
func DefaultServer() string {
	v, _ := LookupServer()
	return v
}

// DefaultToken 返回环境变量里的远程访问 token。
func DefaultToken() string {
	return strings.TrimSpace(os.Getenv("HANDOFF_TOKEN"))
}

// TokenFile 返回本机存放 token 明文的路径。
func TokenFile() string {
	v, _ := LookupTokenFile()
	return v
}

// DefaultAddr 返回 serve 的监听地址。
func DefaultAddr() string {
	if v := strings.TrimSpace(os.Getenv("HANDOFF_ADDR")); v != "" {
		return v
	}
	return "127.0.0.1:8787"
}

// Template 是 `handoff config init` 写出的模板。
const Template = `# handoff 唯一的配置文件。一个实例只认一个源：mode = "local" 或 "remote"。
#
# 想换源就改这里，不要再用环境变量或 --server 到处覆盖；
# 配置文件的位置固定（~/.handoff/config.toml），不跟着项目目录走。
#
# 注意：环境变量 HANDOFF_SERVER / HANDOFF_DB 的优先级高于本文件，
# 长期使用请把它们从 shell 配置里删掉，只留这一份。

mode = "local"          # local | remote；留空则按 server 是否配置推断
# server = "https://handoff.example.com"   # 远程服务地址，末尾不带 /mcp
# db = "~/.handoff/handoff.db"             # local 模式下的库路径
# token_file = "~/.handoff/token"          # 远程 token 的存放位置
`

func expand(p string) string {
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[2:])
		}
	}
	return p
}
