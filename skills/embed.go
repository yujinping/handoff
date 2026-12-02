// Package skills 把仓库里的内置技能打进二进制。
//
// 技能的唯一源仍然是 skills/<name>/ 下的文件；go:embed 在构建时把它们读进来，
// 所以装好的 handoff 二进制可以自己把技能铺到本机，不需要再回到仓库。
// 注意改技能仍然只改源文件，不要改客户端里的副本。
package skills

import "embed"

// Files 按 skills/<name>/ 组织，与仓库目录一一对应。
//
//go:embed all:handoff
var Files embed.FS
