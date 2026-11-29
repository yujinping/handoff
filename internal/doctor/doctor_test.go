package doctor

import (
	"strings"
	"testing"

	"github.com/yujinping/handoff/internal/store"
)

func TestParseClientRemoteJSONC(t *testing.T) {
	data := []byte(`// Zed settings
// 注释与尾逗号都存在
{
  "context_servers": {
    "handoff": {
      "url": "https://mem.example.com/mcp",
      "headers": { "Authorization": "Bearer hd_abc12345_secret" },
    },
  },
}`)
	c := parseClient("zed", "/tmp/settings.json", data)
	if c.Mode != ModeRemote {
		t.Fatalf("mode = %q, want %q", c.Mode, ModeRemote)
	}
	if c.Target != "https://mem.example.com/mcp" {
		t.Fatalf("target = %q", c.Target)
	}
	if c.rawToken != "hd_abc12345_secret" {
		t.Fatalf("rawToken = %q", c.rawToken)
	}
	if c.Token != Mask("hd_abc12345_secret") {
		t.Fatalf("token = %q", c.Token)
	}
}

func TestParseClientRemoteYAML(t *testing.T) {
	data := []byte(`- id: mcp-handoff
  serverName: handoff
  transport: streamable-http
  url: https://mem.example.com/mcp
  headers:
    Authorization: Bearer hd_yaml_token
- id: mcp-other
  serverName: other
  url: https://other.example.com/mcp
`)
	c := parseClient("dsh:web", "/tmp/cordis.patch.yml", data)
	if c.Mode != ModeRemote || c.Target != "https://mem.example.com/mcp" {
		t.Fatalf("mode/target = %q/%q", c.Mode, c.Target)
	}
	if c.rawToken != "hd_yaml_token" {
		t.Fatalf("rawToken = %q", c.rawToken)
	}
}

func TestParseClientLocalStdio(t *testing.T) {
	data := []byte(`{"mcpServers":{"handoff":{"command":"handoff","args":["mcp"]}}}`)
	c := parseClient("cursor", "/tmp/mcp.json", data)
	if c.Mode != ModeLocal {
		t.Fatalf("mode = %q, want %q", c.Mode, ModeLocal)
	}
	if c.Target != "handoff mcp" {
		t.Fatalf("target = %q", c.Target)
	}
}

func TestParseClientUnsetAndUnknown(t *testing.T) {
	unset := parseClient("cursor", "x", []byte(`{"mcpServers":{"other":{"url":"https://x/mcp"}}}`))
	if unset.Mode != ModeUnset {
		t.Fatalf("unset mode = %q", unset.Mode)
	}
	unknown := parseClient("cursor", "x", []byte(`{"note":"see handoff docs"}`))
	if unknown.Mode != ModeUnknown {
		t.Fatalf("unknown mode = %q", unknown.Mode)
	}
}

func TestEvaluateNoServerButRemoteClients(t *testing.T) {
	r := Report{
		Token: Token{raw: "hd_local"},
		DB:    DB{Exists: true},
		Repo:  Repo{Key: "github.com/a/b"},
		Clients: []Client{{
			Name: "zed", Mode: ModeRemote, Target: "https://x/mcp",
			Token: Mask("hd_local"), rawToken: "hd_local",
		}},
	}
	f := evaluate(r)
	if !hasWarn(f, "没设 HANDOFF_SERVER") {
		t.Fatalf("want warn about missing HANDOFF_SERVER, got %#v", f)
	}
}

func TestEvaluateTwoStoresIsWarn(t *testing.T) {
	r := Report{
		Token:  Token{raw: "hd_ok"},
		DB:     DB{Exists: true, Path: "/tmp/handoff.db", Stats: storeStats(6)},
		Remote: Remote{URL: "https://x/mcp"},
		Repo:   Repo{Key: "github.com/a/b"},
	}
	f := evaluate(r)
	if !hasWarn(f, "本地库还压着 6 条待接手") || !hasWarn(f, "handoff migrate") {
		t.Fatalf("want warn about leftover local pending with a migrate hint, got %#v", f)
	}
}

func TestEvaluateConfigModeContradiction(t *testing.T) {
	r := Report{
		Token:  Token{raw: "hd_ok"},
		Config: Config{Path: "/tmp/config.toml", Exists: true, Mode: "local", Source: "env HANDOFF_SERVER"},
		Remote: Remote{URL: "https://x/mcp"},
		DB:     DB{Exists: true},
	}
	if !hasWarn(evaluate(r), "mode = \"local\"") {
		t.Fatalf("want warn when config says local but server is set")
	}
}

func TestEvaluateNoConfigIsNote(t *testing.T) {
	r := Report{DB: DB{Exists: true}, Remote: Remote{}}
	if !hasNote(evaluate(r), "还没有固定位置的配置文件") {
		t.Fatalf("want note suggesting handoff config init")
	}
}

func TestEvaluateTokenMismatch(t *testing.T) {
	r := Report{
		Token:  Token{raw: "hd_new"},
		Remote: Remote{URL: "https://x/mcp"},
		DB:     DB{Exists: true},
		Clients: []Client{{
			Name: "zed", Mode: ModeRemote, Target: "https://x/mcp",
			rawToken: "hd_old", Token: Mask("hd_old"),
		}},
	}
	if !hasWarn(evaluate(r), "token") {
		t.Fatalf("want warn about token mismatch")
	}
}

func TestEvaluateClean(t *testing.T) {
	r := Report{
		Token:  Token{raw: "hd_same"},
		Remote: Remote{URL: "https://x/mcp"},
		DB:     DB{Exists: true},
		Repo:   Repo{Key: "github.com/a/b"},
		Clients: []Client{{
			Name: "zed", Mode: ModeRemote, Target: "https://x/mcp",
			rawToken: "hd_same", Token: Mask("hd_same"),
		}},
	}
	if code := (Report{Findings: evaluate(r)}).ExitCode(); code != 0 {
		t.Fatalf("exit code = %d, want 0 (%#v)", code, evaluate(r))
	}
}

func TestRenderContainsSections(t *testing.T) {
	r := Collect(Options{DBPath: "/nonexistent/handoff.db", Dir: t.TempDir()})
	var b strings.Builder
	r.Render(&b)
	out := b.String()
	for _, want := range []string{"运行环境", "数据源", "MCP 客户端", "检查"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
}

func hasNote(fs []Finding, substr string) bool {
	for _, f := range fs {
		if f.Level == LevelNote && strings.Contains(f.Text, substr) {
			return true
		}
	}
	return false
}

func hasWarn(fs []Finding, substr string) bool {
	for _, f := range fs {
		if f.Level == LevelWarn && strings.Contains(f.Text, substr) {
			return true
		}
	}
	return false
}
func storeStats(pending int) store.Stats {
	return store.Stats{Projects: 1, Pending: pending}
}
