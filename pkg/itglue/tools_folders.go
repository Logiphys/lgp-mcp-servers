package itglue

import (
	"context"
	"fmt"
	"strconv"

	"github.com/Logiphys/lgp-mcp-servers/pkg/apihelper"
	"github.com/Logiphys/lgp-mcp-servers/pkg/mcputil"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// JSON numbers in tool arguments are decoded as float64.
const maxID = 1<<53 - 1

func requiredID(req mcp.CallToolRequest, name string) (int, error) {
	id, err := mcputil.IntArgument(req.GetArguments(), name, 0, 1, maxID)
	if err != nil || id == 0 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return id, nil
}

func pageResult(items []map[string]any, meta *apihelper.PaginationMeta) *mcp.CallToolResult {
	if len(items) == 0 {
		return mcputil.TextResult("No results found.")
	}
	return mcputil.JSONResult(map[string]any{
		"items": items,
		"pagination": map[string]int{
			"current_page": meta.CurrentPage,
			"total_pages":  meta.TotalPages,
			"total_count":  meta.TotalCount,
		},
	})
}

func registerFolderTools(srv *server.MCPServer, c *Client) {
	common := []mcp.ToolOption{
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithOpenWorldHintAnnotation(true),
		mcp.WithNumber("organization_id", mcp.Required(), mcp.Min(1)),
	}
	list := append(common,
		mcp.WithNumber("parent_id", mcp.Min(0), mcp.Description("Direct children of this folder. Use 0 for root or omit for all folders.")),
		mcp.WithNumber("page_number", mcp.Min(1), mcp.DefaultNumber(1)),
		mcp.WithNumber("page_size", mcp.Min(1), mcp.DefaultNumber(50)),
	)
	detail := append(common, mcp.WithNumber("id", mcp.Required(), mcp.Min(1)))
	srv.AddTool(mcp.NewTool("list_document_folders", append(list,
		mcp.WithDescription("List document folders and recursive document counts."))...), c.folders("document", false))
	srv.AddTool(mcp.NewTool("get_document_folder", append(detail,
		mcp.WithDescription("Get a document folder and its recursive document count."))...), c.folders("document", true))
	srv.AddTool(mcp.NewTool("list_password_folders", append(list,
		mcp.WithDescription("List password folder metadata and visible recursive counts."))...), c.folders("password", false))
	srv.AddTool(mcp.NewTool("get_password_folder", append(detail,
		mcp.WithDescription("Get password folder metadata and its visible recursive count."))...), c.folders("password", true))
}

func (c *Client) folders(kind string, detail bool) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		org, err := requiredID(req, "organization_id")
		if err != nil {
			return mcputil.ErrorResult(err), nil
		}
		path := fmt.Sprintf("/organizations/%d/relationships/%s_folders", org, kind)
		query := "?with_total_" + kind + "s_count=true"
		if detail {
			id, err := requiredID(req, "id")
			if err != nil {
				return mcputil.ErrorResult(err), nil
			}
			item, err := c.Get(ctx, path+"/"+strconv.Itoa(id)+query)
			if err != nil {
				return mcputil.ErrorResult(err), nil
			}
			return mcputil.JSONResult(folderMetadata(item, kind)), nil
		}
		args := req.GetArguments()
		filters := map[string]string{}
		if _, ok := args["parent_id"]; ok {
			parent, err := mcputil.IntArgument(args, "parent_id", 0, 0, maxID)
			if err != nil {
				return mcputil.ErrorResult(err), nil
			}
			filters["parent_id"] = strconv.Itoa(parent)
		}
		page, err := mcputil.IntArgument(args, "page_number", 1, 1, maxID)
		if err != nil {
			return mcputil.ErrorResult(err), nil
		}
		size, err := mcputil.IntArgument(args, "page_size", 50, 1, maxID)
		if err != nil {
			return mcputil.ErrorResult(err), nil
		}
		items, meta, err := c.List(ctx, path+query, filters, page, size)
		if err != nil {
			return mcputil.ErrorResult(err), nil
		}
		for i, item := range items {
			items[i] = folderMetadata(item, kind)
		}
		return pageResult(items, meta), nil
	}
}

// The direct passwords-count includes deleted and inaccessible records.
func folderMetadata(item map[string]any, kind string) map[string]any {
	result := map[string]any{}
	for _, key := range []string{"id", "type", "organization-id", "name", "parent-id", "ancestor-ids", "restricted", "total-" + kind + "s-count"} {
		if value, ok := item[key]; ok {
			result[key] = value
		}
	}
	return result
}
