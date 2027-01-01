package autotask

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/Logiphys/lgp-mcp-servers/pkg/mcputil"
	"github.com/mark3labs/mcp-go/mcp"
)

// billingCodeType is a numeric picklist, distinct from useType. Resolve it
// afresh for each lookup and create so a previous listing cannot authorize a write.
func (c *Client) activityTypes(ctx context.Context) (map[float64]string, error) {
	unavailable := fmt.Errorf("activity code types unavailable from Autotask")
	fields, err := c.GetFieldInfo(ctx, "BillingCodes")
	if err != nil {
		return nil, unavailable
	}
	types := make(map[float64]string)
	activityStatus := make(map[string]bool)
	for _, field := range fields {
		if field["name"] != "billingCodeType" || field["isPickList"] != true {
			continue
		}
		values, _ := field["picklistValues"].([]any)
		for _, raw := range values {
			entry, _ := raw.(map[string]any)
			value, _ := entry["value"].(string)
			id, err := strconv.ParseInt(value, 10, 32)
			if err != nil {
				return nil, unavailable
			}
			key := float64(id)
			if _, duplicate := types[key]; duplicate {
				return nil, unavailable
			}
			active, ok := entry["isActive"].(bool)
			label, _ := entry["label"].(string)
			label = strings.TrimSpace(label)
			if !ok || label == "" {
				return nil, unavailable
			}
			switch label {
			case "InternalActivity", "Internal Activity":
				label = "InternalActivity"
			case "GeneralActivity", "General Activity":
				label = "GeneralActivity"
			default:
				label = ""
			}
			if label != "" {
				if _, duplicate := activityStatus[label]; duplicate {
					return nil, unavailable
				}
				activityStatus[label] = active
			}
			if !active {
				label = ""
			}
			types[key] = label
		}
	}
	// With no active type, only two explicit inactive statuses establish an empty catalog.
	internal, hasInternal := activityStatus["InternalActivity"]
	general, hasGeneral := activityStatus["GeneralActivity"]
	if internal || general || (hasInternal && hasGeneral) {
		return types, nil
	}
	return nil, unavailable
}

func (c *Client) listActivityCodes(ctx context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	types, err := c.activityTypes(ctx)
	if err != nil {
		return mcputil.ErrorResult(err), nil
	}
	unavailable := mcputil.ErrorResult(fmt.Errorf("activity code lookup unavailable from Autotask"))
	items := make([]map[string]any, 0)
	filters := []Filter{{Op: "eq", Field: "isActive", Value: true}}
	seen := make(map[string]bool)
	for next := ""; ; {
		if seen[next] {
			return unavailable, nil
		}
		seen[next] = true
		page, err := c.QueryPage(ctx, "BillingCodes", filters, QueryOpts{}, next)
		if err != nil {
			return unavailable, nil
		}
		for _, item := range page.Items {
			if item["isActive"] == false {
				continue
			}
			t, ok := item["billingCodeType"].(float64)
			label, known := types[t]
			if item["isActive"] != true || !ok || !known {
				return unavailable, nil
			}
			if label == "" {
				continue
			}
			id, valid := validLineID(item["id"])
			name, _ := item["name"].(string)
			if !valid || strings.TrimSpace(name) == "" {
				return unavailable, nil
			}
			items = append(items, map[string]any{"id": id, "name": name, "billingCodeType": label})
		}
		if page.NextPageURL == nil {
			return mcputil.JSONResult(map[string]any{"items": items}), nil
		}
		next = *page.NextPageURL
	}
}

func (c *Client) verifyActivityCode(ctx context.Context, id int) error {
	types, err := c.activityTypes(ctx)
	if err != nil {
		return err
	}
	item, err := c.Get(ctx, "BillingCodes", id)
	t, ok := item["billingCodeType"].(float64)
	if err != nil || item["id"] != float64(id) || item["isActive"] != true || !ok || types[t] == "" {
		return fmt.Errorf("cannot verify internalBillingCodeID as an active activity code. Check list_activity_codes")
	}
	return nil
}
