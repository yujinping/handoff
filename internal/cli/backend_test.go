package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yujinping/handoff/internal/httpapi"
	"github.com/yujinping/handoff/internal/service"
)

// remote 模式没有服务地址时必须直接报错，而不是退回本地库。
func TestOpenBackendRemoteRequiresServer(t *testing.T) {
	_, closeFn, err := openBackend(common{mode: "remote", token: "hd_test"})
	if err == nil {
		if closeFn != nil {
			closeFn()
		}
		t.Fatal("remote 模式没有 server 时应当报错")
	}
	if !strings.Contains(err.Error(), "没有服务地址") {
		t.Fatalf("错误信息应说明缺少服务地址，实际：%v", err)
	}
}

// remote 模式只构造 HTTP 客户端，不碰本地数据库（handoff mcp 也走这条路径）。
func TestOpenBackendRemoteDoesNotTouchDB(t *testing.T) {
	db := filepath.Join(t.TempDir(), "handoff.db")
	b, closeFn, err := openBackend(common{
		mode:   "remote",
		server: "http://127.0.0.1:1",
		token:  "hd_test",
		db:     db,
	})
	if err != nil {
		t.Fatalf("remote 模式不应报错：%v", err)
	}
	defer closeFn()

	if _, ok := b.(*httpapi.Client); !ok {
		t.Fatalf("remote 模式应返回 HTTP 客户端，实际 %T", b)
	}
	if _, err := os.Stat(db); !os.IsNotExist(err) {
		t.Fatalf("remote 模式不应创建本地库 %s", db)
	}
}

// local 模式忽略 server，直接打开（必要时创建）本地库。
func TestOpenBackendLocalIgnoresServer(t *testing.T) {
	db := filepath.Join(t.TempDir(), "handoff.db")
	b, closeFn, err := openBackend(common{
		mode:   "local",
		server: "http://127.0.0.1:1",
		db:     db,
	})
	if err != nil {
		t.Fatalf("local 模式不应报错：%v", err)
	}
	defer closeFn()

	if _, ok := b.(*service.Service); !ok {
		t.Fatalf("local 模式应返回本地 service，实际 %T", b)
	}
	if _, err := os.Stat(db); err != nil {
		t.Fatalf("local 模式应创建本地库：%v", err)
	}
}
