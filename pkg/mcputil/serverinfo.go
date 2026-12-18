package mcputil

import (
	"context"
	_ "embed"
	"runtime"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// ServerInfo holds metadata about an MCP server binary.
type ServerInfo struct {
	Name      string // e.g. "autotask-mcp"
	Version   string // set via ldflags or "dev"
	BuildDate string // set via ldflags, e.g. "2026-04-02T09:30:00Z"
}

//go:embed locales/en/server_info.txt
var serverInfoDescription string

// RegisterServerInfoTool adds server_info to the MCP server.
func RegisterServerInfoTool(srv *server.MCPServer, info ServerInfo) {
	toolName := "server_info"

	srv.AddTool(
		mcp.NewTool(toolName,
			mcp.WithDescription(strings.TrimSpace(serverInfoDescription)),
			mcp.WithReadOnlyHintAnnotation(true),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			buildDate := info.BuildDate
			if buildDate == "" {
				buildDate = "dev"
			}
			return JSONResult(map[string]any{
				"server":     info.Name,
				"version":    info.Version,
				"build_date": buildDate,
				"developer":  "Logiphys Datensysteme GmbH",
				"website":    "https://logiphys.de",
				"runtime":    runtime.Version(),
				"os":         runtime.GOOS,
				"arch":       runtime.GOARCH,
			}), nil
		},
	)
}
