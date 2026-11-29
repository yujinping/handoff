// Package model 是 handoff 的领域类型，不绑定任何存储或传输实现。
//
// 存储层（store）、远程客户端（httpapi）、业务层（service）与入口层
// （CLI / MCP / HTTP）都只依赖这里的结构，避免让上层反过来依赖 SQLite 的类型。
package model

import "time"

// Project 是一个远程 git 仓库的记录。
type Project struct {
	ID          int64
	RemoteKey   string
	DisplayName string
	CreatedAt   time.Time
}

// Handoff 是一条不可变的交接快照。
type Handoff struct {
	// RepoKey 是归一化后的项目键，仅用于展示，不落库。
	RepoKey       string
	ProjectID     int64
	Workstream    string
	Revision      int
	Goal          string
	State         string
	NextSteps     []string
	Files         []string
	Decisions     []string
	OpenQuestions []string
	Client        string
	SessionID     string
	CreatedAt     time.Time
	AckedAt       *time.Time
	AckedBy       string
}

// Summary 是列表视图，不携带完整正文。
type Summary struct {
	// RepoKey 是归一化后的项目键，仅用于展示，不落库。
	RepoKey    string
	Workstream string
	Revision   int
	Goal       string
	State      string
	Client     string
	SessionID  string
	CreatedAt  time.Time
}

// Stats 是一个数据源的规模概览，供 doctor 与排障使用。
type Stats struct {
	Projects int `json:"projects"`
	// Pending 是“每个 workstream 最新一条且未确认”的交接数，与 list 的口径一致。
	Pending int `json:"pending"`
	Tokens  int `json:"tokens"`
}
