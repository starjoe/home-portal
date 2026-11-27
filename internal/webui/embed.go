package webui

import "embed"

// DistFS 内嵌前端 Vite 生产构建产物（internal/webui/dist）
//
//go:embed all:dist
var DistFS embed.FS
