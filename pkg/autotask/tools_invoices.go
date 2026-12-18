package autotask

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/Logiphys/lgp-mcp-servers/pkg/mcputil"
	"github.com/mark3labs/mcp-go/mcp"
)

func invoiceFilters(args map[string]any) ([]Filter, error) {
	var filters []Filter
	for _, field := range []string{"companyID", "invoiceNumber"} {
		if v, ok := args[field]; ok {
			filters = append(filters, Filter{Op: "eq", Field: field, Value: v})
		}
	}
	for _, key := range []string{"invoiceDateAfter", "invoiceDateBefore", "createdAfter"} {
		raw, ok := args[key]
		if !ok {
			continue
		}
		date, err := ParseContractTime(raw)
		if err != nil {
			return nil, fmt.Errorf("%s must be a YYYY-MM-DD date or ISO 8601 timestamp", key)
		}
		field, op := "invoiceDateTime", "gte"
		switch key {
		case "createdAfter":
			field = "createDateTime"
		case "invoiceDateBefore":
			op = "lte"
			if len(raw.(string)) == len(time.DateOnly) {
				op = "lt"
				date = date.AddDate(0, 0, 1)
			}
		}
		filters = append(filters, Filter{Op: op, Field: field, Value: date.UTC().Format(time.RFC3339Nano)})
	}
	return filters, nil
}

func (c *Client) searchInvoices(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	filters, err := invoiceFilters(args)
	if err != nil {
		return mcputil.ErrorResult(err), nil
	}
	page, err := mcputil.IntArgument(args, "page", 1, 1, math.MaxInt32)
	if err != nil {
		return mcputil.ErrorResult(err), nil
	}
	size, err := mcputil.IntArgument(args, "pageSize", 25, 1, 500)
	if err != nil {
		return mcputil.ErrorResult(err), nil
	}
	var next string
	if _, ok := args["nextPageUrl"]; ok {
		next, err = req.RequireString("nextPageUrl")
		if err != nil || next == "" {
			return mcputil.ErrorResult(fmt.Errorf("nextPageUrl must be a non-empty string")), nil
		}
	}

	summary := map[string]any{"page": page, "pageSize": size}
	var items []map[string]any
	newest, valid := args["newestFirst"].(bool)
	if _, supplied := args["newestFirst"]; supplied && !valid {
		return mcputil.ErrorResult(fmt.Errorf("newestFirst must be a boolean")), nil
	}
	if newest {
		if next != "" {
			return mcputil.ErrorResult(fmt.Errorf("use page instead of nextPageUrl with newestFirst")), nil
		}
		var more bool
		items, more, err = c.newestInvoices(ctx, filters, page, size)
		if err != nil {
			return mcputil.ErrorResult(err), nil
		}
		summary["hasMore"] = more
		if more {
			summary["hint"] = fmt.Sprintf("Use page:%d with newestFirst and the same filters and pageSize", page+1)
		}
	} else {
		result, err := c.numberedPage(ctx, "Invoices", filters, QueryOpts{PageSize: size}, page, next)
		if err != nil {
			return mcputil.ErrorResult(err), nil
		}
		items = result.Items
		summary["nextPageUrl"] = result.NextPageURL
		summary["hasMore"] = result.NextPageURL != nil
		if result.NextPageURL != nil {
			summary["hint"] = "Pass nextPageUrl with the same filters and pageSize"
		}
	}
	summary["returned"] = len(items)
	response := map[string]any{"items": c.EnhanceWithNames(ctx, items), "summary": summary}
	if len(items) == 0 {
		response["error"] = "No invoices found"
	}
	return mcputil.JSONResult(response), nil
}

// Autotask orders by ID only. A complete recent window is sufficient if it
// contains the requested page and at least one more invoice. Otherwise search
// the full range so sparse histories and exact last pages work too.
func (c *Client) newestInvoices(ctx context.Context, filters []Filter, page, size int) ([]map[string]any, bool, error) {
	end := page * size
	if !slices.ContainsFunc(filters, func(f Filter) bool { return f.Field == "invoiceDateTime" }) {
		since := time.Now().UTC().AddDate(0, 0, -31).Format(time.RFC3339)
		recent := append(filters, Filter{Op: "gte", Field: "invoiceDateTime", Value: since})
		items, err := c.topInvoices(ctx, recent, end+1)
		if err != nil {
			return nil, false, err
		}
		if len(items) > end {
			return items[end-size : end], true, nil
		}
	}
	items, err := c.topInvoices(ctx, filters, end+1)
	if err != nil {
		return nil, false, err
	}
	return items[min(end-size, len(items)):min(end, len(items))], len(items) > end, nil
}

func (c *Client) topInvoices(ctx context.Context, filters []Filter, limit int) ([]map[string]any, error) {
	type invoice struct {
		date time.Time
		id   int
		item map[string]any
	}
	var top []invoice
	seen := make(map[string]bool)
	for cursor := ""; ; {
		if seen[cursor] {
			return nil, fmt.Errorf("repeated query continuation")
		}
		seen[cursor] = true
		result, err := c.QueryPage(ctx, "Invoices", filters, QueryOpts{PageSize: 500}, cursor)
		if err != nil {
			return nil, err
		}
		for _, item := range result.Items {
			date, err := ParseContractTime(item["invoiceDateTime"])
			id, ok := toInt(item["id"])
			if err != nil || !ok {
				return nil, fmt.Errorf("invalid invoiceDateTime or id in invoice response")
			}
			top = append(top, invoice{date, id, item})
		}
		slices.SortFunc(top, func(a, b invoice) int {
			return cmp.Or(b.date.Compare(a.date), cmp.Compare(b.id, a.id))
		})
		if len(top) > limit {
			top = slices.Delete(top, limit, len(top))
		}
		if result.NextPageURL == nil {
			break
		}
		cursor = *result.NextPageURL
	}
	items := make([]map[string]any, len(top))
	for i, entry := range top {
		items[i] = entry.item
	}
	return items, nil
}

type invoiceFile struct {
	ID          int    `json:"id"`
	ContentType string `json:"contentType"`
	FileName    string `json:"fileName"`
	FileSize    int    `json:"fileSize"`
	Data        []byte `json:"data"`
}

func (c *Client) getInvoiceFile(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	id, err := mcputil.IntArgument(args, "invoiceID", 0, 1, int(math.Min(math.MaxInt, (1<<53)-1)))
	if err != nil || id == 0 {
		return mcputil.ErrorResult(fmt.Errorf("invoiceID must be a positive integer")), nil
	}
	endpoint := "InvoicePDF"
	if format, ok := args["format"]; ok && format != "pdf" {
		if format != "xml" {
			return mcputil.ErrorResult(fmt.Errorf("format must be pdf or xml")), nil
		}
		endpoint = "InvoiceMarkupXML"
	}
	result, err := c.middleware.Execute(ctx, func() (any, error) {
		body, err := c.http.Get(ctx, fmt.Sprintf("/Invoices/%d/%s", id, endpoint), nil)
		if err != nil {
			return nil, err
		}
		var file invoiceFile
		if endpoint == "InvoicePDF" {
			if err := json.Unmarshal(body, &file); err != nil {
				return nil, fmt.Errorf("parsing invoice PDF: %w", err)
			}
			if file.ID != id || !bytes.HasPrefix(file.Data, []byte("%PDF-")) || file.FileSize != len(file.Data) {
				return nil, fmt.Errorf("invalid invoice PDF response")
			}
		} else {
			var resp struct {
				Markup string `json:"invoiceMarkup"`
			}
			if err := json.Unmarshal(body, &resp); err != nil {
				return nil, fmt.Errorf("parsing invoice XML: %w", err)
			}
			markup := resp.Markup
			if strings.HasPrefix(strings.TrimSpace(markup), "&lt;") {
				markup = html.UnescapeString(markup)
			}
			if strings.TrimSpace(markup) == "" {
				return nil, fmt.Errorf("empty invoice XML response")
			}
			file = invoiceFile{id, "application/xml", fmt.Sprintf("invoice-%d.xml", id), len(markup), []byte(markup)}
		}
		return file, nil
	})
	if err != nil {
		return mcputil.ErrorResult(err), nil
	}
	return mcputil.JSONResult(result), nil
}
