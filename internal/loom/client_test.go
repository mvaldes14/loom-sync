package loom

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUpsertRequestAndRetry(t *testing.T) {
	n := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		if r.URL.Path != "/v1/knowledge.upsert" {
			t.Errorf("path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Errorf("missing auth")
		}
		var body map[string]any
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
		}
		if body["source_uri"] != "obsidian://vault/a.md" {
			t.Errorf("uri %v", body["source_uri"])
		}
		if body["original_filename"] != "a.md" || body["blob_content_type"] != "text/markdown" || body["original_bytes_b64"] != "IyBB" {
			t.Errorf("original Markdown not preserved: %+v", body)
		}
		if n == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"doc_id":"id","source_uri":"obsidian://vault/a.md"}`))
	}))
	defer s.Close()
	c := New(s.URL, "secret", "org", "ns")
	c.HTTP = s.Client()
	out, e := c.Upsert(context.Background(), "obsidian://vault/a.md", "A", "# A")
	if e != nil {
		t.Fatal(e)
	}
	if out.DocID != "id" || n != 2 {
		t.Fatalf("out=%+v calls=%d", out, n)
	}
}
