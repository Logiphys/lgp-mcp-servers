package autotask

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Logiphys/lgp-mcp-servers/pkg/mcputil"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const billingFields = `{"fields":[{"name":"billingCodeType","isPickList":true,"picklistValues":[
	{"value":"17","label":"InternalActivity","isActive":true},
	{"value":"31","label":"General Activity","isActive":true},
	{"value":"3","label":"Material","isActive":true}
]}]}`

const activeCode = `{"id":42,"name":"Training","isActive":true,"billingCodeType":17,"unitCost":999}`

func timeTools(t *testing.T, dispatch bool, handler http.HandlerFunc) func(string, map[string]any) *mcp.CallToolResult {
	t.Helper()
	client, _ := setupTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		want := ""
		if r.Method == http.MethodPost && r.URL.Path == "/TimeEntries" {
			want = "4711"
		}
		if got := r.Header.Get(ImpersonationHeader); got != want {
			t.Errorf("%s actor = %q, want %q", r.URL.Path, got, want)
		}
		handler(w, r)
	})
	srv := server.NewMCPServer("test", "1")
	registerTimeBillingTools(srv, client, testLogger())
	registerMetaTools(srv, client, testLogger())
	return func(name string, args map[string]any) *mcp.CallToolResult {
		t.Helper()
		if dispatch {
			params := map[string]any{"toolName": name}
			maps.Copy(params, args)
			name, args = "execute_tool", params
		}
		meta := map[string]any{mcputil.ActorMetaKey: map[string]any{"autotask_resource_id": 4711}}
		return callTool(t, srv, name, args, meta)
	}
}

func TestTimeEntryDiscovery(t *testing.T) {
	srv := server.NewMCPServer("test", "1")
	registerTimeBillingTools(srv, nil, testLogger())
	schema := srv.GetTool("create_time_entry").Tool.InputSchema
	if !slices.Equal(schema.Required, []string{"resourceID", "dateWorked", "hoursWorked"}) ||
		schema.Properties["ticketID"] == nil || schema.Properties["internalBillingCodeID"] == nil {
		t.Fatalf("unexpected schema %+v", schema)
	}
	hint := srv.GetTool("list_activity_codes").Tool.Annotations.ReadOnlyHint
	if hint == nil || !*hint || !slices.Contains(ToolCategories["time_billing"], "list_activity_codes") ||
		RouteIntent("list activity codes for time")["suggested_tool"] != "list_activity_codes" {
		t.Fatal("missing read-only activity code lookup in time/billing tools")
	}
}

func TestListActivityCodes(t *testing.T) {
	for _, dispatch := range []bool{false, true} {
		for _, tc := range []struct {
			name, response, want string
		}{
			{"active", `{"items":[` + activeCode + `,
				{"id":13,"name":"Hidden","isActive":false,"billingCodeType":31},
				{"id":99,"name":"Material","isActive":true,"billingCodeType":3,"useType":3}],
				"pageDetails":{"nextPageUrl":"http://HOST/BillingCodes/query/next?page=2"}}`,
				`{"items":[{"id":42,"name":"Training","billingCodeType":"InternalActivity"},{"id":7,"name":"Admin","billingCodeType":"GeneralActivity"}]}`},
			{"empty", `{"items":[],"pageDetails":{"nextPageUrl":null}}`, `{"items":[]}`},
			{"missing items", `{"pageDetails":{"nextPageUrl":null}}`, ""},
			{"unavailable", "", ""},
			{"inactive types", `{"items":[` + activeCode + `],"pageDetails":{"nextPageUrl":null}}`, `{"items":[]}`},
			{"inactive and missing", `{"items":[],"pageDetails":{"nextPageUrl":null}}`, ""},
			{"inactive and unrecognized", `{"items":[{"id":7,"name":"Admin","billingCodeType":31,"isActive":true}],"pageDetails":{"nextPageUrl":null}}`, ""},
			{"inactive and padded", `{"items":[{"id":7,"name":"Admin","billingCodeType":31,"isActive":true}],"pageDetails":{"nextPageUrl":null}}`,
				`{"items":[{"id":7,"name":"Admin","billingCodeType":"GeneralActivity"}]}`},
			{"unrecognized types", `{"items":[],"pageDetails":{"nextPageUrl":null}}`, ""},
			{"missing status", `{"items":[` + activeCode + `],"pageDetails":{"nextPageUrl":null}}`, ""},
			{"invalid status", `{"items":[` + activeCode + `],"pageDetails":{"nextPageUrl":null}}`, ""},
			{"missing label", `{"items":[` + activeCode + `],"pageDetails":{"nextPageUrl":null}}`, ""},
			{"invalid label", `{"items":[` + activeCode + `],"pageDetails":{"nextPageUrl":null}}`, ""},
		} {
			t.Run(fmt.Sprintf("%t/%s", dispatch, tc.name), func(t *testing.T) {
				call := timeTools(t, dispatch, func(w http.ResponseWriter, r *http.Request) {
					switch r.Method + " " + r.URL.Path {
					case "GET /BillingCodes/entityInformation/fields":
						fields := billingFields
						switch tc.name {
						case "inactive types":
							fields = strings.Replace(fields, `"isActive":true`, `"isActive":false`, 2)
						case "inactive and missing", "inactive and unrecognized", "inactive and padded":
							fields = strings.Replace(fields, `"isActive":true`, `"isActive":false`, 1)
							switch tc.name {
							case "inactive and missing":
								fields = strings.Replace(fields, `{"value":"31","label":"General Activity","isActive":true},`, "", 1)
							case "inactive and unrecognized":
								fields = strings.Replace(fields, "General Activity", "Other", 1)
							case "inactive and padded":
								fields = strings.Replace(fields, "General Activity", "General Activity ", 1)
							}
						case "unrecognized types":
							fields = strings.ReplaceAll(fields, "Activity", "Other")
						case "missing status":
							fields = strings.Replace(fields, `,"isActive":true`, "", 1)
						case "invalid status":
							fields = strings.Replace(fields, `"isActive":true`, `"isActive":"true"`, 1)
						case "missing label":
							fields = strings.Replace(fields, `"label":"InternalActivity",`, "", 1)
						case "invalid label":
							fields = strings.Replace(fields, `"InternalActivity"`, `123`, 1)
						}
						fmt.Fprint(w, fields)
					case "POST /BillingCodes/query":
						if tc.response == "" {
							http.Error(w, "private", http.StatusForbidden)
							return
						}
						fmt.Fprint(w, strings.Replace(tc.response, "HOST", r.Host, 1))
					case "POST /BillingCodes/query/next":
						fmt.Fprint(w, `{"items":[{"id":7,"name":"Admin","billingCodeType":31,"isActive":true}],"pageDetails":{"nextPageUrl":null}}`)
					default:
						t.Errorf("unexpected request %s", r.URL)
					}
				})
				res := call("list_activity_codes", nil)
				text := resultText(t, res)
				if tc.want == "" {
					if !res.IsError || !strings.Contains(text, "unavailable") || strings.Contains(text, "private") {
						t.Fatalf("lookup failure = %s", text)
					}
					return
				}
				var got, want any
				if res.IsError || json.Unmarshal([]byte(text), &got) != nil || json.Unmarshal([]byte(tc.want), &want) != nil || !reflect.DeepEqual(got, want) {
					t.Fatalf("lookup = %s, want %s", text, tc.want)
				}
			})
		}
	}
}

func TestCreateTimeEntry(t *testing.T) {
	for _, dispatch := range []bool{false, true} {
		for _, tc := range []struct {
			name                string
			codeType, rejection int
		}{
			{"ticket", 0, 0}, {"internal", 17, 0}, {"general", 31, 0},
			{"vendor rejection", 17, 422}, {"throttled", 17, 429}, {"server error", 17, 503},
		} {
			t.Run(fmt.Sprintf("%t/%s", dispatch, tc.name), func(t *testing.T) {
				args := map[string]any{
					"resourceID": 8.0, "dateWorked": "2026-12-01", "hoursWorked": 1.5,
					"summaryNotes": "Training", "internalNotes": "private", "roleID": 4.0,
					"startDateTime": "2026-12-01T10:00:00Z", "endDateTime": "2026-12-01T11:30:00Z",
				}
				if tc.codeType == 0 {
					args["ticketID"], args["billingCodeID"] = 9.0, 21.0
				} else {
					args["internalBillingCodeID"] = 42.0
				}
				want := maps.Clone(args)
				if tc.codeType != 0 {
					want["isNonBillable"], want["showOnInvoice"] = true, false
					if tc.codeType == 31 {
						args["isNonBillable"], args["showOnInvoice"] = true, false
					}
				}
				args["autotask_resource_id"] = 999
				var writes, checks atomic.Int32
				var stored atomic.Value
				call := timeTools(t, dispatch, func(w http.ResponseWriter, r *http.Request) {
					switch r.Method + " " + r.URL.Path {
					case "GET /BillingCodes/entityInformation/fields":
						if tc.codeType == 0 {
							t.Error("ticket should not require activity metadata")
						}
						fmt.Fprint(w, billingFields)
					case "GET /BillingCodes/42":
						checks.Add(1)
						fmt.Fprintf(w, `{"item":{"id":42,"isActive":true,"billingCodeType":%d}}`, tc.codeType)
					case "POST /TimeEntries":
						writes.Add(1)
						var data map[string]any
						if err := json.NewDecoder(r.Body).Decode(&data); err != nil || !maps.Equal(data, want) {
							t.Errorf("body %v, want %v", data, want)
						}
						if tc.rejection != 0 {
							http.Error(w, "private vendor details", tc.rejection)
							return
						}
						data["id"] = 55
						stored.Store(data)
						fmt.Fprint(w, `{"itemId":55}`)
					case "POST /TimeEntries/query":
						json.NewEncoder(w).Encode(map[string]any{"items": []any{stored.Load()}})
					case "GET /Resources/8":
						fmt.Fprint(w, `{"item":{"firstName":"Sam"}}`)
					default:
						t.Errorf("unexpected request %s", r.URL)
					}
				})
				res := call("create_time_entry", args)
				text := resultText(t, res)
				if writes.Load() != 1 || (checks.Load() == 1) != (tc.codeType != 0) {
					t.Fatalf("writes %d, code checks %d, result %s", writes.Load(), checks.Load(), text)
				}
				if tc.rejection != 0 {
					if !res.IsError || strings.Contains(text, "private") || !strings.Contains(text, "Autotask") {
						t.Fatalf("unsafe or missing vendor error %s", text)
					}
					return
				}
				if res.IsError || !strings.Contains(text, `"itemId":55`) {
					t.Fatalf("create = %s", text)
				}
				list := call("search_time_entries", map[string]any{"resourceID": 8})
				var out struct{ Items []map[string]any }
				if list.IsError || json.Unmarshal([]byte(resultText(t, list)), &out) != nil || len(out.Items) != 1 {
					t.Fatalf("readback = %s", resultText(t, list))
				}
				for _, field := range []string{"ticketID", "resourceID", "internalBillingCodeID", "isNonBillable", "showOnInvoice", "hoursWorked"} {
					if out.Items[0][field] != want[field] {
						t.Errorf("readback %s = %v, want %v", field, out.Items[0][field], want[field])
					}
				}
			})
		}
	}
}

func TestTimeEntryInvalidArguments(t *testing.T) {
	for _, dispatch := range []bool{false, true} {
		call := timeTools(t, dispatch, func(w http.ResponseWriter, r *http.Request) {
			t.Errorf("invalid input reached %s", r.URL)
		})
		invalid := []map[string]any{
			{}, {"taskID": 2}, {"ticketID": 9, "taskID": nil}, {"internalBillingCodeID": 42, "taskID": 2},
			{"ticketID": 9, "projectID": 2}, {"internalBillingCodeID": 42, "projectTaskID": 2},
			{"ticketID": 9, "internalBillingCodeID": 42}, {"ticketID": 9, "internalBillingCodeID": nil},
			{"ticketID": 0, "internalBillingCodeID": 42}, {"internalBillingCodeID": 42, "billingCodeID": 42},
			{"internalBillingCodeID": 42, "contractID": nil}, {"internalBillingCodeID": 42, "contractID": 5},
			{"internalBillingCodeID": 42, "isNonBillable": false}, {"internalBillingCodeID": 42, "showOnInvoice": true},
			{"internalBillingCodeID": 42, "isNonBillable": "true"}, {"internalBillingCodeID": 42, "showOnInvoice": nil},
			{"internalBillingCodeID": 42, "ticketId": 9}, {"ticketID": 9, "internalBillingCodeId": 42},
			{"internalBillingCodeID": 42, "timeEntryType": 6}, {"ticketID": 9, "taskId": 2},
			{"internalBillingCodeID": 42, "contractServiceID": 4}, {"internalBillingCodeID": 42, "contractServiceBundleID": 3},
			{"internalBillingCodeID": 42, "startDateTime": "2026-12-01"}, {"ticketID": 9, "endDateTime": "bad"},
			{"internalBillingCodeID": 42, "startDateTime": "2026-12-01T10:00:00Z", "endDateTime": "2026-12-01T11:00:00+01:00"},
			{"ticketID": 9, "startDateTime": "2026-12-01T11:00:00", "endDateTime": "2026-12-01T10:00:00"},
			{"ticketID": 9, "startDateTime": "2026-12-01T10:00:00+01:60"},
			{"internalBillingCodeID": 42, "endDateTime": "2026-12-01T10:00:00-24:00"},
			{"ticketID": 9, "dateWorked": "2026-12-01T10:00:00+24:00"},
			{"internalBillingCodeID": 42, "summaryNotes": map[string]any{}}, {"ticketID": 9, "internalNotes": false},
			{"ticketID": 9, "summaryNotes": strings.Repeat("x", 32001)},
			{"internalBillingCodeID": 42, "dateWorked": "bad"}, {"ticketID": 9, "hoursWorked": 0},
			{"internalBillingCodeID": 42, "hoursWorked": 25}, {"ticketID": 9, "hoursWorked": "1"},
		}
		for _, bad := range []any{nil, 0, -1, 1.5, 1e16, "42", true, []any{42}} {
			invalid = append(invalid, map[string]any{"ticketID": bad}, map[string]any{"internalBillingCodeID": bad},
				map[string]any{"internalBillingCodeID": 42, "resourceID": bad},
				map[string]any{"internalBillingCodeID": 42, "roleID": bad}, map[string]any{"ticketID": 9, "billingCodeID": bad})
		}
		for _, fields := range invalid {
			args := map[string]any{"resourceID": 8, "dateWorked": "2026-12-01", "hoursWorked": 1}
			maps.Copy(args, fields)
			if res := call("create_time_entry", args); !res.IsError {
				t.Errorf("dispatch %t accepted %v", dispatch, args)
			}
		}
		for _, field := range []string{"resourceID", "dateWorked", "hoursWorked"} {
			args := map[string]any{"internalBillingCodeID": 42, "resourceID": 8, "dateWorked": "2026-12-01", "hoursWorked": 1}
			delete(args, field)
			if res := call("create_time_entry", args); !res.IsError {
				t.Errorf("dispatch %t accepted missing %s", dispatch, field)
			}
		}
	}
}

func TestTimeEntryRechecksListedCode(t *testing.T) {
	for _, dispatch := range []bool{false, true} {
		for _, tc := range []struct {
			name, response string
		}{
			{"inactive", `{"item":{"id":42,"isActive":false,"billingCodeType":17}}`},
			{"type changed", `{"item":{"id":42,"isActive":true,"billingCodeType":3,"useType":3}}`},
			{"wrong id", `{"item":{"id":43,"isActive":true,"billingCodeType":17}}`},
			{"unknown", `{"item":null}`},
			{"missing status", `{"item":{"id":42,"billingCodeType":17}}`},
			{"unknown type", `{"item":{"id":42,"isActive":true,"billingCodeType":76}}`},
			{"bad type", `{"item":{"id":42,"isActive":true,"billingCodeType":17.5}}`},
			{"unavailable", ""},
			{"type deactivated", `{"item":` + activeCode + `}`},
			{"missing metadata", ""},
			{"ambiguous metadata", ""},
		} {
			t.Run(fmt.Sprintf("%t/%s", dispatch, tc.name), func(t *testing.T) {
				var metadata, reads atomic.Int32
				call := timeTools(t, dispatch, func(w http.ResponseWriter, r *http.Request) {
					switch r.Method + " " + r.URL.Path {
					case "GET /BillingCodes/entityInformation/fields":
						if metadata.Add(1) > 1 {
							switch tc.name {
							case "type deactivated":
								fmt.Fprint(w, strings.Replace(billingFields, `"isActive":true`, `"isActive":false`, 2))
								return
							case "missing metadata":
								http.Error(w, "private", http.StatusForbidden)
								return
							case "ambiguous metadata":
								fmt.Fprint(w, strings.Replace(billingFields, `"3"`, `"17"`, 1))
								return
							}
						}
						fmt.Fprint(w, billingFields)
					case "POST /BillingCodes/query":
						fmt.Fprintf(w, `{"items":[%s],"pageDetails":{"nextPageUrl":null}}`, activeCode)
					case "GET /BillingCodes/42":
						reads.Add(1)
						if tc.response == "" {
							http.Error(w, "private", http.StatusForbidden)
							return
						}
						fmt.Fprint(w, tc.response)
					default:
						t.Errorf("unexpected request %s %s", r.Method, r.URL)
					}
				})
				list := call("list_activity_codes", nil)
				if list.IsError || !strings.Contains(resultText(t, list), "Training") {
					t.Fatalf("initial list = %s", resultText(t, list))
				}
				res := call("create_time_entry", map[string]any{"internalBillingCodeID": 42, "resourceID": 8, "dateWorked": "2026-12-01", "hoursWorked": 1})
				if !res.IsError || strings.Contains(resultText(t, res), "private") || metadata.Load() != 2 {
					t.Fatalf("failed verification = %s", resultText(t, res))
				}
				if strings.HasSuffix(tc.name, "metadata") != (reads.Load() == 0) {
					t.Errorf("unexpected exact code reads %d", reads.Load())
				}
			})
		}
	}
}
