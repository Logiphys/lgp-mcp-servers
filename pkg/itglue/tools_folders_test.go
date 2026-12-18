package itglue

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func TestDocumentAndFolderTools(t *testing.T) {
	const base = "/organizations/7/relationships/"
	const docs = base + "documents"
	const list = `{"data":[{"type":"documents","id":"5","attributes":{"name":"Runbook"}}],"meta":{"current-page":2,"total-pages":3,"total-count":5}}`
	const item = `{"data":{"type":"documents","id":"5","attributes":{"published-at":"today","api-key-published-by":12,"sections":[{"content":"<p>First</p>"},{"content":"Second"}]}}}`
	type args = map[string]any
	for _, tt := range []struct {
		name, tool     string
		args           args
		path, query    string
		status         int
		response, want string
	}{
		{"defaults", "search_documents", args{"organization_id": 7, "name": "X"}, docs, "filter[name]=X&page[number]=1&page[size]=50", 200, `{"data":[]}`, "No results found."},
		{"all folders active", "search_documents", args{"organization_id": 7, "all_folders": true, "archived": false, "page_number": 2, "page_size": 2}, docs, "filter[document_folder_id]=null&filter[archived]=false&page[number]=2&page[size]=2", 200, list, `"total_count": 5`},
		{"one folder archived", "search_documents", args{"organization_id": 7, "document_folder_id": 8, "document_id": 0, "archived": true}, docs, "filter[document_folder_id]=8&filter[document_id]=0&filter[archived]=true&page[number]=1&page[size]=50", 200, list, "Runbook"},
		{"children", "search_documents", args{"organization_id": 7, "document_id": 5}, docs, "filter[document_id]=5&page[number]=1&page[size]=50", 200, list, "Runbook"},
		{"conflicting folders", "search_documents", args{"organization_id": 7, "all_folders": true, "document_folder_id": 8}, "", "", 0, "", ""},
		{"ignored folder", "search_documents", args{"organization_id": 7, "document_id": 4, "document_folder_id": 0}, "", "", 0, "", ""},
		{"bad archive", "search_documents", args{"organization_id": 7, "archived": "no"}, "", "", 0, "", ""},
		{"bad folder", "search_documents", args{"organization_id": 7, "document_folder_id": 2.5}, "", "", 0, "", ""},
		{"missing org", "list_document_folders", args{}, "", "", 0, "", ""},
		{"bad parent", "list_password_folders", args{"organization_id": 7, "parent_id": -1}, "", "", 0, "", ""},
		{"bad page", "list_password_folders", args{"organization_id": 7, "page_size": 0}, "", "", 0, "", ""},
		{"missing id", "get_password_folder", args{"organization_id": 7}, "", "", 0, "", ""},
		{"denied read", "get_password_folder", args{"organization_id": 7, "id": 2}, base + "password_folders/2", "with_total_passwords_count=true", 403, "", "HTTP 403"},
		{"document content", "get_document", args{"organization_id": 7, "id": 5}, docs + "/5", "", 200, item, "First"},
		{"legacy publish", "publish_document", args{"document_id": 5}, "/documents/5/publish", "", 200, item, "published-at"},
		{"scoped publish", "publish_document", args{"organization_id": 7, "document_id": 5}, docs + "/5/publish", "", 200, item, "api-key-published-by"},
		{"bad organization", "publish_document", args{"organization_id": 0, "document_id": 5}, "", "", 0, "", ""},
		{"denied publish", "publish_document", args{"organization_id": 7, "document_id": 5}, docs + "/5/publish", "", 403, "", "HTTP 403"},
		{"no redirect", "publish_document", args{"document_id": 5}, "/documents/5/publish", "", 307, "", "HTTP 307"},
		{"no replay", "publish_document", args{"document_id": 5}, "/documents/5/publish", "", 503, "", "HTTP 503"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var calls atomic.Int32
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				method := "GET"
				if tt.tool == "publish_document" {
					method = "PATCH"
				}
				q, _ := url.ParseQuery(tt.query)
				body, _ := io.ReadAll(r.Body)
				if r.Method != method || r.URL.Path != tt.path || !reflect.DeepEqual(r.URL.Query(), q) || len(body) > 0 || r.Header.Get("x-api-key") != "test-api-key" {
					t.Errorf("unexpected request %s %s body %s", r.Method, r.URL, body)
				}
				if tt.status == 307 {
					w.Header().Set("Location", "/other")
				}
				if tt.status > 0 {
					w.WriteHeader(tt.status)
				}
				fmt.Fprint(w, tt.response)
			}))
			defer api.Close()
			c := newTestClient(t, api)
			c.enableFolderReads = true
			srv := server.NewMCPServer("test", "1")
			RegisterTools(srv, c, slog.Default())
			req := mcp.CallToolRequest{}
			req.Params.Arguments = tt.args
			result, err := srv.GetTool(tt.tool).Handler(t.Context(), req)
			if err != nil || result.IsError != (tt.status != 200) || !strings.Contains(result.Content[0].(mcp.TextContent).Text, tt.want) {
				t.Fatalf("result=%v err=%v", result, err)
			}
			if (tt.status == 0 && calls.Load() != 0) || (tt.status != 0 && calls.Load() != 1) {
				t.Fatalf("unexpected calls %d", calls.Load())
			}
		})
	}
}

func TestFolderOptIn(t *testing.T) {
	for _, kind := range []string{"document", "password"} {
		for _, op := range []string{"list", "get"} {
			name := op + "_" + kind + "_folder"
			if op == "list" {
				name += "s"
			}
			t.Run(name, func(t *testing.T) {
				api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					path := "/organizations/7/relationships/" + kind + "_folders"
					q := "with_total_" + kind + "s_count=true"
					attrs := map[string]any{"name": "Restricted", "passwords-count": 90, "password": "secret", "total-" + kind + "s-count": 3}
					response := jsonAPISingleResponse("8", kind+"-folders", attrs)
					if op == "list" {
						q += "&filter[parent_id]=0&page[number]=1&page[size]=50"
						response = jsonAPIListResponse("8", kind+"-folders", attrs)
					} else {
						path += "/8"
					}
					want, _ := url.ParseQuery(q)
					if r.Method != "GET" || r.URL.Path != path || !reflect.DeepEqual(r.URL.Query(), want) {
						t.Errorf("unexpected %s %s", r.Method, r.URL)
					}
					fmt.Fprint(w, response)
				}))
				defer api.Close()
				for _, enabled := range []bool{false, true} {
					c := NewClient(Config{BaseURL: api.URL, EnableFolderReads: enabled}, slog.Default())
					srv := server.NewMCPServer("test", "1")
					RegisterTools(srv, c, slog.Default())
					tool := srv.GetTool(name)
					search := srv.GetTool("search_documents")
					_, advertised := search.Tool.InputSchema.Properties["all_folders"]
					if (tool != nil) != enabled || advertised != enabled {
						t.Fatal("unexpected registration")
					}
					req := mcp.CallToolRequest{}
					if !enabled {
						req.Params.Arguments = map[string]any{"organization_id": 7, "all_folders": true}
						result, err := search.Handler(t.Context(), req)
						if err != nil || !result.IsError {
							t.Fatal("disabled search accepted folder filter")
						}
						continue
					}
					if tool.Tool.Annotations.ReadOnlyHint == nil || !*tool.Tool.Annotations.ReadOnlyHint {
						t.Fatal("expected read only")
					}
					args := map[string]any{"organization_id": 7}
					if op == "list" {
						args["parent_id"] = 0
					} else {
						args["id"] = 8
					}
					req.Params.Arguments = args
					result, err := tool.Handler(t.Context(), req)
					if err != nil || result.IsError {
						t.Fatalf("result=%v err=%v", result, err)
					}
					text := result.Content[0].(mcp.TextContent).Text
					if !strings.Contains(text, "Restricted") || !strings.Contains(text, "total-"+kind+"s-count") || strings.Contains(text, "secret") || strings.Contains(text, `"passwords-count"`) || strings.Contains(text, "pagination") != (op == "list") {
						t.Errorf("unexpected metadata %s", text)
					}
				}
			})
		}
	}
}
