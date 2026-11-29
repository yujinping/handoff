package backend_test

import (
	"github.com/yujinping/handoff/internal/backend"
	"github.com/yujinping/handoff/internal/httpapi"
	"github.com/yujinping/handoff/internal/service"
)

// 两个实现必须始终满足 Backend；签名漂移在这里就会编译失败。
var (
	_ backend.Backend = (*service.Service)(nil)
	_ backend.Backend = (*httpapi.Client)(nil)
)
