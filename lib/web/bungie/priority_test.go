package bungie

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"raidhub/lib/web/zeus"
)

func TestRequestPriorityHeader(t *testing.T) {
	got := make(chan string, 3)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- r.Header.Get(zeus.PriorityHeader)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ErrorCode":1,"ErrorStatus":"Success","Response":{}}`))
	}))
	defer server.Close()

	c := &BungieClient{httpClient: server.Client(), scheme: "http", host: strings.TrimPrefix(server.URL, "http://")}

	_, _ = c.GetCommonSettings(context.Background())
	if h := <-got; h != "" {
		t.Fatalf("bulk request sent priority %q, want none", h)
	}

	_, _ = c.GetCommonSettings(zeus.WithPriority(context.Background(), zeus.PriorityRealtime))
	if h := <-got; h != zeus.PriorityRealtime {
		t.Fatalf("context priority sent %q, want realtime", h)
	}

	c.priority = zeus.PriorityRealtime // process-wide (Atlas)
	_, _ = c.GetCommonSettings(context.Background())
	if h := <-got; h != zeus.PriorityRealtime {
		t.Fatalf("client priority sent %q, want realtime", h)
	}
}
