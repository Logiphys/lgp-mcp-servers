package autotask

import (
	"context"
	_ "embed"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Logiphys/lgp-mcp-servers/pkg/mcputil"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

//go:embed locales/en/list_activity_codes.txt
var listActivityCodesDescription string

//go:embed locales/en/create_time_entry.txt
var createTimeEntryDescription string

func registerTimeBillingTools(srv *server.MCPServer, client *Client, _ *slog.Logger) {
	// === TIME ENTRIES ===

	addTool(srv,
		mcp.NewTool("list_activity_codes",
			mcp.WithDescription(strings.TrimSpace(listActivityCodesDescription)),
			mcp.WithReadOnlyHintAnnotation(true),
		), client.listActivityCodes,
	)

	// autotask_create_time_entry
	addTool(srv,
		mcp.NewTool("create_time_entry",
			mcp.WithDescription(strings.TrimSpace(createTimeEntryDescription)),
			mcp.WithNumber("ticketID", mcp.Description("Ticket ID to log time against"), mcp.Min(1), mcp.MultipleOf(1)),
			mcp.WithNumber("internalBillingCodeID", mcp.Description("Active code ID from list_activity_codes"), mcp.Min(1), mcp.MultipleOf(1)),
			mcp.WithNumber("resourceID", mcp.Description("Resource (technician) ID"), mcp.Required()),
			mcp.WithString("dateWorked", mcp.Description("Date worked (YYYY-MM-DD)"), mcp.Required()),
			mcp.WithNumber("hoursWorked", mcp.Description("Number of hours worked"), mcp.Required()),
			mcp.WithString("summaryNotes", mcp.Description("Summary notes visible to customer")),
			mcp.WithString("internalNotes", mcp.Description("Internal notes not visible to customer")),
			mcp.WithNumber("roleID", mcp.Description("Role ID for this time entry")),
			mcp.WithNumber("billingCodeID", mcp.Description("Ticket billing code ID")),
			mcp.WithString("startDateTime", mcp.Description("Start date/time (ISO 8601)")),
			mcp.WithString("endDateTime", mcp.Description("End date/time (ISO 8601)")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			data, err := timeEntryData(req)
			if err != nil {
				return mcputil.ErrorResult(err), nil
			}
			if codeID, internal := data["internalBillingCodeID"].(int); internal {
				if err := client.verifyActivityCode(ctx, codeID); err != nil {
					return mcputil.ErrorResult(err), nil
				}
			}
			id, err := client.Create(ctx, "TimeEntries", data)
			if err != nil {
				if strings.HasPrefix(err.Error(), "HTTP 4") {
					return mcputil.ErrorResult(fmt.Errorf("time entry rejected by Autotask. Check the entry and permissions")), nil
				}
				return mcputil.ErrorResult(fmt.Errorf("time entry creation unconfirmed by Autotask. Check time entries before retrying")), nil
			}
			return mcputil.TextResult(FormatCreateResult("TimeEntry", id)), nil
		},
	)

	// autotask_search_time_entries
	addTool(srv,
		mcp.NewTool("search_time_entries",
			mcp.WithDescription("Search for time entries in Autotask"),
			mcp.WithNumber("ticketID", mcp.Description("Filter by ticket ID")),
			mcp.WithNumber("resourceID", mcp.Description("Filter by resource ID")),
			mcp.WithString("dateWorkedStart", mcp.Description("Filter entries on or after this date (YYYY-MM-DD)")),
			mcp.WithString("dateWorkedEnd", mcp.Description("Filter entries on or before this date (YYYY-MM-DD)")),
			mcp.WithNumber("page", mcp.Description("Page number"), mcp.Min(1)),
			mcp.WithNumber("pageSize", mcp.Description("Results per page"), mcp.Min(1), mcp.Max(500)),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(true),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			args := req.GetArguments()
			var filters []Filter
			if v, ok := args["ticketID"]; ok {
				filters = append(filters, Filter{Op: "eq", Field: "ticketID", Value: v})
			}
			if v, ok := args["resourceID"]; ok {
				filters = append(filters, Filter{Op: "eq", Field: "resourceID", Value: v})
			}
			if v, ok := args["dateWorkedStart"]; ok {
				filters = append(filters, Filter{Op: "gte", Field: "dateWorked", Value: v})
			}
			if v, ok := args["dateWorkedEnd"]; ok {
				filters = append(filters, Filter{Op: "lte", Field: "dateWorked", Value: v})
			}
			items, err := client.Query(ctx, "TimeEntries", filters, QueryOpts{
				Page:     req.GetInt("page", 1),
				PageSize: req.GetInt("pageSize", 25),
				MaxSize:  500,
			})
			if err != nil {
				return mcputil.ErrorResult(err), nil
			}
			if len(items) == 0 {
				return mcputil.TextResult(FormatNotFound("time entries", map[string]any{})), nil
			}
			items = client.EnhanceWithNames(ctx, items)
			return mcputil.TextResult(FormatSearchResult("search_time_entries", items, req.GetInt("page", 1), req.GetInt("pageSize", 25))), nil
		},
	)

	// === BILLING ITEMS ===

	// autotask_search_billing_items
	addTool(srv,
		mcp.NewTool("search_billing_items",
			mcp.WithDescription("Search for billing items in Autotask"),
			mcp.WithNumber("ticketID", mcp.Description("Filter by ticket ID")),
			mcp.WithNumber("invoiceID", mcp.Description("Filter by invoice ID")),
			mcp.WithNumber("companyID", mcp.Description("Filter by company ID")),
			mcp.WithString("itemDateStart", mcp.Description("Filter items on or after this date (YYYY-MM-DD)")),
			mcp.WithString("itemDateEnd", mcp.Description("Filter items on or before this date (YYYY-MM-DD)")),
			mcp.WithNumber("page", mcp.Description("Page number"), mcp.Min(1)),
			mcp.WithNumber("pageSize", mcp.Description("Results per page"), mcp.Min(1), mcp.Max(500)),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(true),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			args := req.GetArguments()
			var filters []Filter
			if v, ok := args["ticketID"]; ok {
				filters = append(filters, Filter{Op: "eq", Field: "ticketID", Value: v})
			}
			if v, ok := args["invoiceID"]; ok {
				filters = append(filters, Filter{Op: "eq", Field: "invoiceID", Value: v})
			}
			if v, ok := args["companyID"]; ok {
				filters = append(filters, Filter{Op: "eq", Field: "companyID", Value: v})
			}
			if v, ok := args["itemDateStart"]; ok {
				filters = append(filters, Filter{Op: "gte", Field: "itemDate", Value: v})
			}
			if v, ok := args["itemDateEnd"]; ok {
				filters = append(filters, Filter{Op: "lte", Field: "itemDate", Value: v})
			}
			items, err := client.Query(ctx, "BillingItems", filters, QueryOpts{
				Page:     req.GetInt("page", 1),
				PageSize: req.GetInt("pageSize", 25),
				MaxSize:  500,
			})
			if err != nil {
				return mcputil.ErrorResult(err), nil
			}
			if len(items) == 0 {
				return mcputil.TextResult(FormatNotFound("billing items", map[string]any{})), nil
			}
			items = client.EnhanceWithNames(ctx, items)
			return mcputil.TextResult(FormatSearchResult("search_billing_items", items, req.GetInt("page", 1), req.GetInt("pageSize", 25))), nil
		},
	)

	// autotask_get_billing_item
	addTool(srv,
		mcp.NewTool("get_billing_item",
			mcp.WithDescription("Get a specific billing item by ID"),
			mcp.WithNumber("id", mcp.Description("Billing item ID"), mcp.Required()),
			mcp.WithReadOnlyHintAnnotation(true),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			id := req.GetInt("id", 0)
			if id == 0 {
				return mcputil.ErrorResult(fmt.Errorf("id is required")), nil
			}
			item, err := client.Get(ctx, "BillingItems", id)
			if err != nil {
				return mcputil.ErrorResult(err), nil
			}
			if item == nil {
				return mcputil.TextResult(FormatNotFound("billing item", map[string]any{"id": id})), nil
			}
			enhanced := client.EnhanceWithNames(ctx, []map[string]any{item})
			return mcputil.TextResult(FormatGetResult(enhanced[0])), nil
		},
	)

	// autotask_search_billing_item_approval_levels
	addTool(srv,
		mcp.NewTool("search_billing_item_approval_levels",
			mcp.WithDescription("Search for billing item approval levels in Autotask"),
			mcp.WithNumber("billingItemID", mcp.Description("Filter by billing item ID")),
			mcp.WithNumber("timeEntryID", mcp.Description("Filter by time entry ID")),
			mcp.WithNumber("approvalLevel", mcp.Description("Filter by approval level")),
			mcp.WithString("approvalDateTimeStart", mcp.Description("Filter approvals on or after this date/time (ISO 8601)")),
			mcp.WithString("approvalDateTimeEnd", mcp.Description("Filter approvals on or before this date/time (ISO 8601)")),
			mcp.WithNumber("page", mcp.Description("Page number"), mcp.Min(1)),
			mcp.WithNumber("pageSize", mcp.Description("Results per page"), mcp.Min(1), mcp.Max(500)),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(true),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			args := req.GetArguments()
			var filters []Filter
			if v, ok := args["billingItemID"]; ok {
				filters = append(filters, Filter{Op: "eq", Field: "billingItemID", Value: v})
			}
			if v, ok := args["timeEntryID"]; ok {
				filters = append(filters, Filter{Op: "eq", Field: "timeEntryID", Value: v})
			}
			if v, ok := args["approvalLevel"]; ok {
				filters = append(filters, Filter{Op: "eq", Field: "approvalLevel", Value: v})
			}
			if v, ok := args["approvalDateTimeStart"]; ok {
				filters = append(filters, Filter{Op: "gte", Field: "approvalDateTime", Value: v})
			}
			if v, ok := args["approvalDateTimeEnd"]; ok {
				filters = append(filters, Filter{Op: "lte", Field: "approvalDateTime", Value: v})
			}
			items, err := client.Query(ctx, "BillingItemApprovalLevels", filters, QueryOpts{
				Page:     req.GetInt("page", 1),
				PageSize: req.GetInt("pageSize", 25),
				MaxSize:  500,
			})
			if err != nil {
				return mcputil.ErrorResult(err), nil
			}
			if len(items) == 0 {
				return mcputil.TextResult(FormatNotFound("billing item approval levels", map[string]any{})), nil
			}
			return mcputil.TextResult(FormatSearchResult("search_billing_item_approval_levels", items, req.GetInt("page", 1), req.GetInt("pageSize", 25))), nil
		},
	)

	// === EXPENSE REPORTS ===

	// autotask_get_expense_report
	addTool(srv,
		mcp.NewTool("get_expense_report",
			mcp.WithDescription("Get a specific expense report by ID"),
			mcp.WithNumber("id", mcp.Description("Expense report ID"), mcp.Required()),
			mcp.WithReadOnlyHintAnnotation(true),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			id := req.GetInt("id", 0)
			if id == 0 {
				return mcputil.ErrorResult(fmt.Errorf("id is required")), nil
			}
			item, err := client.Get(ctx, "ExpenseReports", id)
			if err != nil {
				return mcputil.ErrorResult(err), nil
			}
			if item == nil {
				return mcputil.TextResult(FormatNotFound("expense report", map[string]any{"id": id})), nil
			}
			enhanced := client.EnhanceWithNames(ctx, []map[string]any{item})
			return mcputil.TextResult(FormatGetResult(enhanced[0])), nil
		},
	)

	// autotask_search_expense_reports
	addTool(srv,
		mcp.NewTool("search_expense_reports",
			mcp.WithDescription("Search for expense reports in Autotask"),
			mcp.WithString("searchTerm", mcp.Description("Search by expense report name")),
			mcp.WithNumber("submitterID", mcp.Description("Filter by submitter resource ID")),
			mcp.WithNumber("status", mcp.Description("Filter by status")),
			mcp.WithNumber("page", mcp.Description("Page number"), mcp.Min(1)),
			mcp.WithNumber("pageSize", mcp.Description("Results per page"), mcp.Min(1), mcp.Max(500)),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(true),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			args := req.GetArguments()
			var filters []Filter
			if term := req.GetString("searchTerm", ""); term != "" {
				filters = append(filters, Filter{Op: "contains", Field: "name", Value: term})
			}
			if v, ok := args["submitterID"]; ok {
				filters = append(filters, Filter{Op: "eq", Field: "submitterID", Value: v})
			}
			if v, ok := args["status"]; ok {
				filters = append(filters, Filter{Op: "eq", Field: "status", Value: v})
			}
			items, err := client.Query(ctx, "ExpenseReports", filters, QueryOpts{
				Page:     req.GetInt("page", 1),
				PageSize: req.GetInt("pageSize", 25),
				MaxSize:  500,
			})
			if err != nil {
				return mcputil.ErrorResult(err), nil
			}
			if len(items) == 0 {
				return mcputil.TextResult(FormatNotFound("expense reports", map[string]any{})), nil
			}
			items = client.EnhanceWithNames(ctx, items)
			return mcputil.TextResult(FormatSearchResult("search_expense_reports", items, req.GetInt("page", 1), req.GetInt("pageSize", 25))), nil
		},
	)

	// autotask_create_expense_report
	addTool(srv,
		mcp.NewTool("create_expense_report",
			mcp.WithDescription("Create a new expense report in Autotask"),
			mcp.WithString("name", mcp.Description("Expense report name"), mcp.Required()),
			mcp.WithNumber("submitterID", mcp.Description("Submitter resource ID"), mcp.Required()),
			mcp.WithNumber("status", mcp.Description("Status")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			data := map[string]any{
				"name":        req.GetString("name", ""),
				"submitterID": req.GetInt("submitterID", 0),
			}
			args := req.GetArguments()
			if v, ok := args["status"]; ok {
				data["status"] = v
			}
			id, err := client.Create(ctx, "ExpenseReports", data)
			if err != nil {
				return mcputil.ErrorResult(err), nil
			}
			return mcputil.TextResult(FormatCreateResult("ExpenseReport", id)), nil
		},
	)

	// autotask_create_expense_item
	addTool(srv,
		mcp.NewTool("create_expense_item",
			mcp.WithDescription("Create a new expense item under an expense report"),
			mcp.WithNumber("expenseReportID", mcp.Description("Parent expense report ID"), mcp.Required()),
			mcp.WithString("description", mcp.Description("Description of the expense"), mcp.Required()),
			mcp.WithString("expenseDate", mcp.Description("Date of the expense (YYYY-MM-DD)"), mcp.Required()),
			mcp.WithNumber("expenseAmount", mcp.Description("Amount of the expense"), mcp.Required()),
			mcp.WithNumber("expenseCategory", mcp.Description("Expense category ID")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			parentID := req.GetInt("expenseReportID", 0)
			if parentID == 0 {
				return mcputil.ErrorResult(fmt.Errorf("expenseReportID is required")), nil
			}
			data := map[string]any{
				"expenseReportID": parentID,
				"description":     req.GetString("description", ""),
				"expenseDate":     req.GetString("expenseDate", ""),
				"expenseAmount":   req.GetFloat("expenseAmount", 0),
			}
			args := req.GetArguments()
			if v, ok := args["expenseCategory"]; ok {
				data["expenseCategory"] = v
			}
			id, err := client.CreateChild(ctx, "ExpenseReports", parentID, "Items", data)
			if err != nil {
				return mcputil.ErrorResult(err), nil
			}
			return mcputil.TextResult(FormatCreateResult("ExpenseItem", id)), nil
		},
	)

	_ = server.ToolHandlerFunc(nil)
}

// time.Parse also accepts single-digit hours and normalizes offsets such as +01:60.
var timeEntryTimestamp = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}([.,][0-9]+)?(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])?$`)

func timeEntryData(req mcp.CallToolRequest) (map[string]any, error) {
	args := req.GetArguments()
	_, ticket := args["ticketID"]
	_, internal := args["internalBillingCodeID"]
	if ticket == internal {
		return nil, fmt.Errorf("provide exactly one of ticketID or internalBillingCodeID")
	}
	if _, ok := args["resourceID"]; !ok {
		return nil, fmt.Errorf("resourceID is required")
	}
	date, _ := args["dateWorked"].(string)
	if _, err := ParseContractTime(date); err != nil || (len(date) != len(time.DateOnly) && !timeEntryTimestamp.MatchString(date)) {
		return nil, fmt.Errorf("dateWorked must be a valid date")
	}
	hours := req.GetFloat("hoursWorked", 0)
	if _, str := args["hoursWorked"].(string); str || !(hours > 0 && hours <= 24) {
		return nil, fmt.Errorf("hoursWorked must be a number greater than 0 and at most 24")
	}
	data := map[string]any{"dateWorked": date, "hoursWorked": hours}
	var start, end time.Time
	for field, v := range args {
		switch field {
		case "dateWorked", "hoursWorked", "autotask_resource_id":
			// Only the trusted actor in the request metadata can attribute the write.
		case "resourceID", "ticketID", "internalBillingCodeID", "roleID", "billingCodeID":
			if internal && field == "billingCodeID" {
				return nil, fmt.Errorf("billingCodeID is not allowed for internal time")
			}
			id, err := mcputil.IntArgument(args, field, 0, 1, int(math.Min(math.MaxInt, (1<<53)-1)))
			if err != nil {
				return nil, err
			}
			data[field] = id
		case "summaryNotes", "internalNotes":
			notes, ok := v.(string)
			if !ok || utf8.RuneCountInString(notes) > 32000 {
				return nil, fmt.Errorf("%s must be a string of at most 32000 characters", field)
			}
			data[field] = notes
		case "startDateTime", "endDateTime":
			raw, _ := v.(string)
			stamp, err := ParseContractTime(raw)
			if err != nil || !timeEntryTimestamp.MatchString(raw) {
				return nil, fmt.Errorf("%s must be an ISO 8601 timestamp", field)
			}
			if field == "startDateTime" {
				start = stamp
			} else {
				end = stamp
			}
			data[field] = raw
		case "contractID":
			if internal {
				return nil, fmt.Errorf("contractID is not allowed for internal time")
			}
		case "isNonBillable", "showOnInvoice":
			// Ticket billing defaults are inherited. Internal flags are enforced below.
		default:
			return nil, fmt.Errorf("unsupported time entry argument. Use ticketID or internalBillingCodeID as the only target")
		}
	}
	if data["startDateTime"] != nil && data["endDateTime"] != nil && !start.Before(end) {
		return nil, fmt.Errorf("startDateTime must precede endDateTime")
	}
	if ticket {
		return data, nil
	}
	for field, required := range map[string]bool{"isNonBillable": true, "showOnInvoice": false} {
		if v, ok := args[field]; ok && v != required {
			return nil, fmt.Errorf("%s must be %t for internal time", field, required)
		}
		data[field] = required
	}
	return data, nil
}
