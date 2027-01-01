package autotask

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Logiphys/lgp-mcp-servers/pkg/mcputil"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func TestUpdateTicketSchema(t *testing.T) {
	srv := server.NewMCPServer("test", "1")
	registerTicketTools(srv, nil, nil, testLogger())
	response := srv.HandleMessage(t.Context(), json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	data, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct{ Result mcp.ListToolsResult }
	if err := json.Unmarshal(data, &envelope); err != nil {
		t.Fatal(err)
	}
	for _, tool := range envelope.Result.Tools {
		if tool.Name != "update_ticket" {
			continue
		}
		schema := tool.InputSchema
		queue, _ := schema.Properties["queueID"].(map[string]any)
		description, _ := queue["description"].(string)
		if !slices.Equal(schema.Required, []string{"ticketId"}) || queue["type"] != "number" ||
			queue["minimum"] != 1.0 || queue["multipleOf"] != 1.0 || !strings.Contains(description, "list_queues") {
			t.Fatalf("unexpected required fields %v or queueID schema %v", schema.Required, queue)
		}
		return
	}
	t.Fatal("missing update_ticket")
}

func TestUpdateTicketQueue(t *testing.T) {
	for _, tool := range []string{"update_ticket", "execute_tool"} {
		for _, tc := range []struct {
			name          string
			queue         any
			omitQueue     bool
			missingTicket bool
			category      int
			noActor       bool
			rejection     string
			stale         bool
			wantError     string
		}{
			{name: "active", queue: 42, category: 1},
			{name: "omitted", omitQueue: true},
			{name: "no actor", queue: 42, noActor: true},
			{name: "stale", queue: 42, rejection: "QueueID is inactive", stale: true, wantError: "inactive. Check list_queues"},
			{name: "unknown queue", queue: 42, rejection: "Queue 42 not found.", stale: true, wantError: "inactive. Check list_queues"},
			{name: "different queue", queue: 42, rejection: "Queue ID 17 is inactive", wantError: "list_queues and the ticket category"},
			{name: "category", queue: 42, category: 2, wantError: "queueID is not allowed for this ticket category"},
			{name: "ambiguous", queue: 42, rejection: "Check queue and category", wantError: "list_queues and the ticket category"},
			{name: "inactive assignee", queue: 42, rejection: "Assigned resource is inactive for this queue", wantError: "list_queues and the ticket category"},
			{name: "invalid assignee", queue: 42, rejection: "Invalid assignedResourceID for this queue and ticket category", wantError: "list_queues and the ticket category"},
			{name: "without queue rejected", omitQueue: true, rejection: "Invalid status", wantError: "update"},
			{name: "missing ticket", missingTicket: true, queue: 42, wantError: "ticketId"},
			{name: "null", queue: nil, wantError: "queueID"},
			{name: "numeric string", queue: "42", wantError: "queueID"},
			{name: "text", queue: "private-queue", wantError: "queueID"},
			{name: "zero", queue: 0, wantError: "queueID"},
			{name: "negative", queue: -1, wantError: "queueID"},
			{name: "fraction", queue: 42.5, wantError: "queueID"},
			{name: "boolean", queue: true, wantError: "queueID"},
			{name: "too large", queue: 1e16, wantError: "queueID"},
		} {
			t.Run(tool+"/"+tc.name, func(t *testing.T) {
				initial := map[string]any{
					"id": 9.0, "ticketCategory": float64(tc.category), "queueID": 3.0,
					"status": 1.0, "assignedResourceID": 6.0,
				}
				wantBody := map[string]any{
					"id": 9.0, "status": 5.0, "assignedResourceID": 7.0,
					"title": "private-title", "description": "private-description",
				}
				if tc.queue == 42 {
					wantBody["queueID"] = 42.0
				}
				meta := map[string]any{mcputil.ActorMetaKey: map[string]any{"autotask_resource_id": 4711}}
				wantActor := "4711"
				if tc.noActor {
					meta, wantActor = nil, ""
				}

				var calls ticketUpdateCalls
				api := httptest.NewServer(ticketUpdateAPI(t, maps.Clone(initial), wantBody, wantActor, tc.rejection, &calls))
				defer api.Close()
				var logs bytes.Buffer
				logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
				client := NewClient(Config{BaseURL: api.URL}, logger)
				srv := server.NewMCPServer("test", "1")
				RegisterTools(srv, client, NewPicklistCache(client, logger), logger)

				args := map[string]any{
					"status": 5, "assignedResourceID": 7, "autotask_resource_id": 999,
					"title": "private-title", "description": "private-description",
				}
				if !tc.missingTicket {
					args["ticketId"] = 9
				}
				if tool == "execute_tool" {
					args["toolName"] = "update_ticket"
				}
				listQueues := func() []PicklistValue {
					t.Helper()
					list := callTool(t, srv, "list_queues", nil, meta)
					var queues struct{ Items []PicklistValue }
					if list.IsError || json.Unmarshal([]byte(resultText(t, list)), &queues) != nil {
						t.Fatal("could not list queues")
					}
					return queues.Items
				}
				if tc.queue == 42 {
					queues := listQueues()
					if len(queues) != 1 {
						t.Fatal("expected one active queue")
					}
					id, err := strconv.Atoi(queues[0].Value)
					if err != nil {
						t.Fatal(err)
					}
					args["queueID"] = id
				} else if !tc.omitQueue {
					args["queueID"] = tc.queue
				}

				res := callTool(t, srv, tool, args, meta)
				text := resultText(t, res)
				if res.IsError != (tc.wantError != "") || !strings.Contains(text, tc.wantError) {
					t.Errorf("unexpected result, expected error hint %q", tc.wantError)
				}
				if strings.Contains(text, "private-") || strings.Contains(logs.String(), "private-") {
					t.Error("ticket or vendor content exposed")
				}
				if tc.queue == 42 {
					if calls.fields.Load() != 1 {
						t.Error("update should not fetch ticket metadata")
					}
					queues := listQueues()
					if tc.stale {
						if calls.fields.Load() != 2 || len(queues) != 0 {
							t.Error("list_queues did not refresh and exclude the inactive queue")
						}
					} else if calls.fields.Load() != 1 || len(queues) != 1 {
						t.Error("unexpected queue cache invalidation")
					}
				}
				wantWrites := int32(1)
				if tc.missingTicket || (!tc.omitQueue && tc.queue != 42) {
					wantWrites = 0
				}
				if calls.writes.Load() != wantWrites {
					t.Errorf("got %d PATCH attempts, want %d", calls.writes.Load(), wantWrites)
				}
				want := maps.Clone(initial)
				if tc.wantError == "" {
					if text != FormatUpdateResult("Ticket", 9) {
						t.Error("unexpected success message")
					}
					maps.Copy(want, wantBody)
				}
				details := callTool(t, srv, "get_ticket_details", map[string]any{"ticketID": 9}, meta)
				var got map[string]any
				if details.IsError || json.Unmarshal([]byte(resultText(t, details)), &got) != nil {
					t.Fatal("could not read back ticket")
				}
				delete(got, "_assignedResourceName")
				if !maps.Equal(got, want) {
					t.Error("unexpected ticket state after update")
				}
			})
		}
	}
}

type ticketUpdateCalls struct {
	fields atomic.Int32
	writes atomic.Int32
}

func ticketUpdateAPI(t *testing.T, ticket, wantBody map[string]any, wantActor, vendorError string, calls *ticketUpdateCalls) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor := r.Header.Get(ImpersonationHeader)
		if r.Method == http.MethodGet && actor != "" {
			t.Error("read must not impersonate")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /Tickets/entityInformation/fields":
			calls.fields.Add(1)
			fmt.Fprintf(w, `{"fields":[{"name":"queueID","isPickList":true,"picklistValues":[{"value":"42","label":"Support","isActive":%t}]}]}`, calls.writes.Load() == 0)
		case "GET /Tickets/9":
			_ = json.NewEncoder(w).Encode(map[string]any{"item": ticket})
		case "GET /Resources/6", "GET /Resources/7":
			fmt.Fprint(w, `{"item":{"firstName":"Test"}}`)
		case "PATCH /Tickets":
			calls.writes.Add(1)
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !maps.Equal(body, wantBody) || actor != wantActor {
				t.Errorf("unexpected PATCH fields or actor (queueID=%v, actor=%q)", body["queueID"], actor)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			rejection := vendorError
			if ticket["ticketCategory"] == 2.0 && body["queueID"] == 42.0 {
				rejection = "QueueID is not allowed for this ticket category"
			}
			if rejection != "" {
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string][]string{"errors": {rejection, "private-vendor private-title"}})
				return
			}
			maps.Copy(ticket, body)
			fmt.Fprint(w, `{"itemId":9}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}
}
