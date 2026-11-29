// Package backend 定义入口层（CLI / MCP / HTTP）共用的后端接口。
//
// 一个实例只认一个源：本地 SQLite（*service.Service）或远程 REST
// （*httpapi.Client）。入口层只依赖这个接口，不关心数据存在哪里，
// 因此 handoff mcp 也能跟随配置模式，而不再固定打开本地库。
package backend

import (
	"context"

	"github.com/yujinping/handoff/internal/model"
	"github.com/yujinping/handoff/internal/service"
)

// Backend 是交接的四个基本操作。repo 一律传 origin 远程地址，由实现负责归一化。
type Backend interface {
	Save(ctx context.Context, in service.SaveInput) (*model.Handoff, error)
	List(ctx context.Context, rawRepo string, limit int) ([]model.Summary, error)
	Load(ctx context.Context, rawRepo, workstream string) (*model.Handoff, error)
	Ack(ctx context.Context, rawRepo, workstream, by string) (*model.Handoff, error)
}
