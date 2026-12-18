package autotask

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/server"
)

func invoiceServer(t *testing.T, handler http.HandlerFunc) *server.MCPServer {
	t.Helper()
	client, _ := setupTestServer(t, handler)
	srv := server.NewMCPServer("test", "1")
	registerFinancialTools(srv, client, testLogger())
	return srv
}

func TestInvoicePagination(t *testing.T) {
	srv := invoiceServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/Companies/7" {
			fmt.Fprint(w, `{"item":{"companyName":"Acme"}}`)
			return
		}
		var payload struct {
			Filter     []Filter
			MaxRecords int
		}
		want := []Filter{{Op: "and", Items: []Filter{
			{Op: "eq", Field: "companyID", Value: float64(7)},
			{Op: "eq", Field: "invoiceNumber", Value: "INV"},
			{Op: "gte", Field: "invoiceDateTime", Value: "2026-01-01T00:00:00Z"},
			{Op: "lt", Field: "invoiceDateTime", Value: "2026-02-01T00:00:00Z"},
			{Op: "gte", Field: "createDateTime", Value: "2026-01-02T11:00:00Z"},
		}}}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || r.Method != "POST" ||
			payload.MaxRecords != 1 || !reflect.DeepEqual(payload.Filter, want) {
			t.Errorf("unexpected query %+v: %v", payload, err)
		}
		switch r.URL.RequestURI() {
		case "/Invoices/query":
			fmt.Fprintf(w, `{"items":[{"id":11,"companyID":7}],"pageDetails":{"nextPageUrl":"http://%s/Invoices/query/next?paging=a"}}`, r.Host)
		case "/Invoices/query/next?paging=a":
			fmt.Fprintf(w, `{"items":[],"pageDetails":{"nextPageUrl":"http://%s/Invoices/query/next?paging=b"}}`, r.Host)
		case "/Invoices/query/next?paging=b":
			fmt.Fprint(w, `{"items":[{"id":22,"companyID":7}],"pageDetails":{"nextPageUrl":null}}`)
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	})
	args := map[string]any{
		"companyID": 7, "invoiceNumber": "INV", "invoiceDateAfter": "2026-01-01",
		"invoiceDateBefore": "2026-01-31", "createdAfter": "2026-01-02T12:00:00+01:00", "pageSize": 1,
	}
	for _, tc := range []struct{ page, id int }{{1, 11}, {2, 0}, {3, 22}, {3, 22}, {4, 0}} {
		page, id := tc.page, tc.id
		args["page"] = page
		result := callTool(t, srv, "search_invoices", args, nil)
		raw := resultText(t, result)
		var got companyResult
		if result.IsError || json.Unmarshal([]byte(raw), &got) != nil || got.Items == nil ||
			got.Summary.Returned != len(got.Items) || got.Summary.Page != page || got.Summary.PageSize != 1 ||
			got.Summary.HasMore != (page < 3) || (got.Summary.NextPageURL != nil) != (page < 3) ||
			!strings.Contains(raw, `"nextPageUrl":`) {
			t.Fatalf("bad page %d: %s", page, raw)
		}
		if id == 0 {
			if len(got.Items) != 0 || !strings.Contains(raw, "No invoices found") {
				t.Fatalf("expected empty page: %s", raw)
			}
		} else if len(got.Items) != 1 || got.Items[0]["id"] != float64(id) || got.Items[0]["_companyName"] != "Acme" {
			t.Fatalf("unexpected invoice: %s", raw)
		}
		if got.Summary.HasMore {
			args["nextPageUrl"] = *got.Summary.NextPageURL
		} else {
			delete(args, "nextPageUrl")
		}
	}
}

func TestInvoiceNumberedPages(t *testing.T) {
	srv := invoiceServer(t, func(w http.ResponseWriter, r *http.Request) {
		page := 1
		if r.URL.Path == "/Invoices/query/next" {
			page, _ = strconv.Atoi(r.URL.Query().Get("paging"))
		}
		rows := make([]map[string]int, 500)
		for i := range rows {
			rows[i] = map[string]int{"id": (page-1)*500 + i + 1}
		}
		var next any
		if page < 25 {
			next = fmt.Sprintf("http://%s/Invoices/query/next?paging=%d", r.Host, page+1)
		}
		json.NewEncoder(w).Encode(map[string]any{"items": rows, "pageDetails": map[string]any{"nextPageUrl": next}})
	})
	for _, page := range []int{10, 25} {
		result := callTool(t, srv, "search_invoices", map[string]any{"page": page, "pageSize": 500}, nil)
		var got companyResult
		if result.IsError || json.Unmarshal([]byte(resultText(t, result)), &got) != nil || len(got.Items) != 500 ||
			got.Items[0]["id"] != float64((page-1)*500+1) || got.Summary.HasMore != (page < 25) {
			t.Fatalf("incorrect invoice page %d", page)
		}
	}
}

func TestNewestInvoices(t *testing.T) {
	srv := invoiceServer(t, func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Filter     []Filter
			MaxRecords int
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.MaxRecords != 500 {
			t.Errorf("bad query: %+v %v", payload, err)
		}
		if payload.Filter[0].Items[0].Field == "invoiceDateTime" {
			// Too few recent invoices. The historical search must continue.
			fmt.Fprint(w, `{"items":[],"pageDetails":{"nextPageUrl":null}}`)
			return
		}
		switch r.URL.RequestURI() {
		case "/Invoices/query":
			var rows []map[string]any
			for i := 1; i <= 10; i++ {
				rows = append(rows, map[string]any{"id": i, "invoiceDateTime": "2020-05-01"})
			}
			json.NewEncoder(w).Encode(map[string]any{"items": rows, "pageDetails": map[string]any{"nextPageUrl": "http://" + r.Host + "/Invoices/query/next?paging=x"}})
		case "/Invoices/query/next?paging=x":
			fmt.Fprint(w, `{"items":[{"id":11,"invoiceDateTime":"2020-05-02T00:00:00Z"},{"id":12,"invoiceDateTime":"2020-04-30"}],"pageDetails":{"nextPageUrl":null}}`)
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	})
	for i, want := range [][]int{{11, 10, 9, 8, 7, 6, 5, 4, 3, 2}, {1, 12}, {}} {
		result := callTool(t, srv, "search_invoices", map[string]any{"newestFirst": true, "pageSize": 10, "page": i + 1}, nil)
		var got companyResult
		raw := resultText(t, result)
		if result.IsError || json.Unmarshal([]byte(raw), &got) != nil || got.Items == nil ||
			got.Summary.HasMore != (i == 0) || got.Summary.NextPageURL != nil || len(got.Items) != len(want) {
			t.Fatalf("bad sorted page: %s", raw)
		}
		for j, id := range want {
			if got.Items[j]["id"] != float64(id) {
				t.Fatalf("want %v, got %s", want, raw)
			}
		}
	}
}

func TestInvoiceFile(t *testing.T) {
	srv := invoiceServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get(ImpersonationHeader) != "" {
			t.Errorf("unexpected method or impersonation")
		}
		switch r.URL.Path {
		case "/Invoices/7/InvoicePDF":
			fmt.Fprint(w, `{"id":7,"fileName":"test.pdf","fileSize":5,"contentType":"application/pdf","data":"JVBERi0="}`)
		case "/Invoices/7/InvoiceMarkupXML":
			fmt.Fprint(w, `{"invoiceMarkup":"<invoice>A &amp; B</invoice>"}`)
		case "/Invoices/8/InvoiceMarkupXML":
			fmt.Fprint(w, `{"invoiceMarkup":"&lt;invoice&gt;A &amp;amp; B&lt;/invoice&gt;"}`)
		default:
			t.Errorf("unexpected path %s", r.URL)
		}
	})
	if !slices.Contains(ToolCategories["financial"], "get_invoice_file") ||
		RouteIntent("get invoice pdf")["suggested_tool"] != "get_invoice_file" {
		t.Fatal("missing invoice file discovery")
	}
	for _, tc := range []struct {
		id                        int
		format, contentType, data string
	}{
		{7, "", "application/pdf", "%PDF-"},
		{7, "xml", "application/xml", "<invoice>A &amp; B</invoice>"},
		{8, "xml", "application/xml", "<invoice>A &amp; B</invoice>"},
	} {
		args := map[string]any{"invoiceID": tc.id}
		if tc.format != "" {
			args["format"] = tc.format
		}
		result := callTool(t, srv, "get_invoice_file", args, nil)
		raw := resultText(t, result)
		var file invoiceFile
		if result.IsError || json.Unmarshal([]byte(raw), &file) != nil || file.ID != tc.id || file.ContentType != tc.contentType ||
			file.FileName == "" || file.FileSize != len(tc.data) || string(file.Data) != tc.data {
			t.Fatalf("unexpected file: %s", raw)
		}
	}
}

func TestInvoiceErrors(t *testing.T) {
	srv := invoiceServer(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s", r.URL)
		w.WriteHeader(400)
	})
	for tool, cases := range map[string][]map[string]any{
		"search_invoices": {
			{"page": 0}, {"pageSize": 501}, {"page": 1.5}, {"nextPageUrl": ""}, {"nextPageUrl": "https://other.invalid/Invoices/query/next?x=y"},
			{"newestFirst": true, "nextPageUrl": "cursor"}, {"invoiceDateAfter": "2026-02-29"}, {"invoiceDateBefore": 42}, {"createdAfter": "invalid"},
		},
		"get_invoice_file": {{}, {"invoiceID": 0}, {"invoiceID": 1.1}, {"invoiceID": 1, "format": "html"}},
	} {
		for _, args := range cases {
			if !callTool(t, srv, tool, args, nil).IsError {
				t.Errorf("accepted %s %v", tool, args)
			}
		}
	}
	broken := invoiceServer(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"items":[]}`)
	})
	for _, args := range []map[string]any{{}, {"newestFirst": true}} {
		if !callTool(t, broken, "search_invoices", args, nil).IsError {
			t.Fatal("accepted missing pageDetails")
		}
	}
	for _, format := range []string{"pdf", "xml"} {
		if !callTool(t, broken, "get_invoice_file", map[string]any{"invoiceID": 1, "format": format}, nil).IsError {
			t.Fatal("accepted missing file")
		}
	}
}
