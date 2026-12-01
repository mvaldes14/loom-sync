package loom

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"
)

type Client struct {
	BaseURL, APIKey, Org, Namespace string
	HTTP                            *http.Client
}
type Result struct {
	DocID     string `json:"doc_id"`
	SourceURI string `json:"source_uri"`
}

type DocumentStatus struct {
	Found bool `json:"found"`
}

func New(url, key, org, ns string) *Client {
	return &Client{url, key, org, ns, &http.Client{Timeout: 30 * time.Second}}
}
func (c *Client) Call(ctx context.Context, op string, in, out any) error {
	b, e := json.Marshal(in)
	if e != nil {
		return e
	}
	var last error
	for i := 0; i < 4; i++ {
		req, e := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(c.BaseURL, "/")+"/v1/"+op, bytes.NewReader(b))
		if e != nil {
			return e
		}
		req.Header.Set("Content-Type", "application/json")
		if c.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+c.APIKey)
		}
		resp, e := c.HTTP.Do(req)
		if e != nil {
			last = e
		} else {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
			if closeErr := resp.Body.Close(); closeErr != nil && resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return closeErr
			}
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return json.Unmarshal(body, out)
			}
			last = fmt.Errorf("loom %s returned HTTP %d", op, resp.StatusCode)
			if resp.StatusCode < 500 && resp.StatusCode != 429 {
				return last
			}
			if resp.StatusCode == 429 {
				if v := resp.Header.Get("Retry-After"); v != "" {
					if d, x := time.ParseDuration(v + "s"); x == nil {
						select {
						case <-ctx.Done():
							return ctx.Err()
						case <-time.After(d):
							continue
						}
					}
				}
			}
		}
		if i < 3 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(1<<i) * 250 * time.Millisecond):
			}
		}
	}
	return last
}
func (c *Client) Exists(ctx context.Context, uri string) (bool, error) {
	var result DocumentStatus
	err := c.Call(ctx, "knowledge.get", map[string]any{"org": c.Org, "namespace": c.Namespace, "source_uri": uri}, &result)
	return result.Found, err
}

func (c *Client) Upsert(ctx context.Context, uri, title, content string) (Result, error) {
	rel := strings.TrimPrefix(uri, "obsidian://vault/")
	in := map[string]any{"org": c.Org, "namespace": c.Namespace, "source_uri": uri, "title": title, "content": content, "original_bytes_b64": base64.StdEncoding.EncodeToString([]byte(content)), "original_filename": path.Base(rel), "blob_content_type": "text/markdown", "source_class": "imported", "metadata": map[string]string{"source": "Obsidian", "publisher": "loom-sync", "relative_path": rel, "content_checksum": fmt.Sprintf("%x", sha256.Sum256([]byte(content)))}}
	var out Result
	e := c.Call(ctx, "knowledge.upsert", in, &out)
	return out, e
}
func (c *Client) Delete(ctx context.Context, uri string) error {
	var out map[string]any
	return c.Call(ctx, "knowledge.delete", map[string]any{"org": c.Org, "namespace": c.Namespace, "source_uri": uri}, &out)
}
