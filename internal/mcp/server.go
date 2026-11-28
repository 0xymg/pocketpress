// Package mcp exposes PocketPress Agent API tools over newline-delimited stdio.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/pocketpress/pocketpress/internal/agent"
)

const protocolVersion = "2025-11-25"
const maxMessage = 16 << 20

type schema map[string]any

type tool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	InputSchema schema `json:"inputSchema"`
	scope       string
	method      string
	path        string
	query       []string
}

func object(properties schema, required ...string) schema {
	result := schema{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		result["required"] = required
	}
	return result
}

var text = schema{"type": "string"}
var number = schema{"type": "integer", "minimum": 1}
var entryID = object(schema{"id": text}, "id")
var kind = schema{"type": "string", "enum": []string{"post", "page"}}

func entryData(create bool) schema {
	props := schema{
		"title": text, "slug": text, "excerpt": text, "content_html": text,
		"seo_title": text, "seo_description": text, "canonical_url": text,
		"seo_noindex": schema{"type": "boolean"},
		"cover_image": schema{"type": "string", "description": "A PocketPress media ID."},
		"og_image":    text, "featured": schema{"type": "boolean"},
		"categories":    schema{"type": "array", "items": text},
		"tags":          schema{"type": "array", "items": text},
		"custom_fields": schema{"type": "object", "description": "Values by field key. null clears a value."},
	}
	if create {
		props["kind"] = kind
		return object(props, "title")
	}
	return object(props)
}

// Working copies return updated_at as the version used for conditional writes.
// The empty version requests creation only, preventing replacement of a concurrent draft.
func workingWrite(data schema) schema {
	props := schema{"id": text, "expected_updated_at": schema{"type": "string", "description": "Most recently read working_draft.updated_at. On first save use an empty string to require that no working copy exists."}}
	if data != nil {
		props["data"] = data
		return object(props, "id", "data")
	}
	return object(props, "id")
}

var tools = []tool{
	{"list_content", "Find PocketPress posts or pages, including drafts visible to this credential.",
		object(schema{"kind": kind, "search": text, "status": text, "page": number, "per_page": number}),
		agent.ReadContent, "GET", "/content", []string{"kind", "search", "status", "page", "per_page"}},
	{"get_content", "Read an entry including its body and custom fields.", entryID, agent.ReadContent, "GET", "/content/{id}", nil},
	{"list_custom_fields", "Discover custom fields for posts or pages.", object(schema{"kind": kind}),
		agent.ReadContent, "GET", "/custom-field-groups", []string{"kind"}},
	{"list_categories", "Discover category IDs for post metadata.", object(schema{}), agent.ReadContent, "GET", "/categories", nil},
	{"list_tags", "Discover tag IDs for post metadata.", object(schema{}), agent.ReadContent, "GET", "/tags", nil},
	{"list_media", "Find media IDs usable in entries.", object(schema{"search": text, "page": number, "per_page": number}),
		agent.ReadMedia, "GET", "/media", []string{"search", "page", "per_page"}},
	{"upload_media", "Upload an image up to 10 MiB, subject to the instance limit.",
		object(schema{"filename": text, "base64": text}, "filename", "base64"), agent.WriteMedia, "POST", "/media", nil},
	{"create_draft", "Create a PocketPress draft for editorial review. Use sanitized HTML-compatible formatting.",
		object(schema{"data": entryData(true)}, "data"), agent.WriteDrafts, "POST", "/content", nil},
	{"update_content", "Edit an entry. Changes outside drafts require the publish permission.",
		object(schema{"id": text, "data": entryData(false)}, "id", "data"), agent.WriteDrafts, "PATCH", "/content/{id}", nil},
	{"get_working_draft", "Read the proposed changes for a published post or page.", entryID,
		agent.ReadContent, "GET", "/content/{id}/working-draft", nil},
	{"save_working_draft", "Create or update proposed changes while the published entry stays live. Saving cancels any schedule on this copy.", workingWrite(entryData(false)),
		agent.WriteDrafts, "PATCH", "/content/{id}/working-draft", nil},
	{"preview_working_draft", "Generate a short-lived preview of proposed changes to a published entry.", entryID,
		agent.ReadPreview, "POST", "/content/{id}/working-draft/preview", nil},
	{"publish_working_draft", "Replace the published entry with its working draft.", workingWrite(nil),
		agent.Publish, "POST", "/content/{id}/working-draft/publish", nil},
	{"schedule_working_draft", "Schedule a working draft to replace the published entry at a future RFC3339 timestamp.", workingWrite(object(schema{"scheduled_for": text}, "scheduled_for")),
		agent.Publish, "POST", "/content/{id}/working-draft/schedule", nil},
	{"submit_for_review", "Submit a draft or proposed changes to a published entry for human review.", entryID,
		agent.WriteDrafts, "POST", "/content/{id}/review/submit", nil},
	{"get_review", "Read editorial review status and requested changes for an entry.", entryID,
		agent.ReadContent, "GET", "/content/{id}/review", nil},
	{"preview_content", "Generate a short-lived preview for an editor.", entryID, agent.ReadPreview, "POST", "/content/{id}/preview", nil},
	{"publish_content", "Make the entry public immediately.", entryID, agent.Publish, "POST", "/content/{id}/publish", nil},
	{"schedule_content", "Schedule the entry to go live at a future RFC3339 timestamp.",
		object(schema{"id": text, "data": object(schema{"scheduled_for": text}, "scheduled_for")}, "id", "data"),
		agent.Publish, "POST", "/content/{id}/schedule", nil},
}

type client struct {
	base  string
	token string
	http  *http.Client
}

func newClient(base, token string) (client, error) {
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return client{}, errors.New("PP_AGENT_URL must be a valid HTTPS base URL")
	}
	ip := net.ParseIP(u.Hostname())
	local := strings.EqualFold(u.Hostname(), "localhost") || (ip != nil && ip.IsLoopback())
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return client{}, errors.New("PP_AGENT_URL requires HTTPS except on loopback")
	}
	if token == "" {
		return client{}, errors.New("PP_AGENT_TOKEN is required")
	}
	return client{strings.TrimRight(u.String(), "/") + "/api/agent/v1", token, &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (c client) request(ctx context.Context, method, path, contentType string, body io.Reader, conditions ...string) (json.RawMessage, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if len(conditions) > 0 {
		if conditions[0] == "" {
			req.Header.Set("If-None-Match", "*")
		} else {
			req.Header.Set("If-Match", `"`+conditions[0]+`"`)
		}
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	response, err := c.http.Do(req)
	if err != nil {
		return nil, errors.New("could not reach the PocketPress Agent API")
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return nil, errors.New("could not read the PocketPress response")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		if json.Valid(raw) {
			return nil, fmt.Errorf("PocketPress HTTP %d: %s", response.StatusCode, raw)
		}
		return nil, fmt.Errorf("PocketPress HTTP %d", response.StatusCode)
	}
	if !json.Valid(raw) {
		return nil, errors.New("PocketPress returned an invalid response")
	}
	return raw, nil
}

func (c client) call(ctx context.Context, t tool, args map[string]json.RawMessage) (json.RawMessage, error) {
	path := t.path
	if strings.Contains(path, "{id}") {
		var id string
		if json.Unmarshal(args["id"], &id) != nil || id == "" || id == "." || id == ".." || strings.Contains(id, "/") {
			return nil, errors.New("provide a valid content ID")
		}
		path = strings.Replace(path, "{id}", url.PathEscape(id), 1)
	}
	query := url.Values{}
	for _, key := range t.query {
		if raw, ok := args[key]; ok {
			var value any
			if err := json.Unmarshal(raw, &value); err != nil {
				return nil, err
			}
			switch value.(type) {
			case string, float64:
				query.Set(key, fmt.Sprint(value))
			default:
				return nil, fmt.Errorf("invalid %s argument", key)
			}
		}
	}
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	if t.Name == "upload_media" {
		var filename, encoded string
		if json.Unmarshal(args["filename"], &filename) != nil || filename == "" ||
			json.Unmarshal(args["base64"], &encoded) != nil || encoded == "" {
			return nil, errors.New("provide filename and base64 arguments")
		}
		if len(encoded) > base64.StdEncoding.EncodedLen(10<<20) {
			return nil, errors.New("MCP media upload is limited to 10 MiB")
		}
		var buffer bytes.Buffer
		writer := multipart.NewWriter(&buffer)
		part, err := writer.CreateFormFile("file", filename)
		if err != nil {
			return nil, err
		}
		size, err := io.Copy(part, base64.NewDecoder(base64.StdEncoding, strings.NewReader(encoded)))
		if err != nil || size > 10<<20 {
			return nil, errors.New("provide valid base64 for an image up to 10 MiB")
		}
		if err := writer.Close(); err != nil {
			return nil, err
		}
		return c.request(ctx, t.method, path, writer.FormDataContentType(), &buffer)
	}
	var conditions []string
	if raw, ok := args["expected_updated_at"]; ok {
		if _, supported := t.InputSchema["properties"].(schema)["expected_updated_at"]; !supported {
			return nil, errors.New("this tool does not accept expected_updated_at")
		}
		var expected *string
		if err := json.Unmarshal(raw, &expected); err != nil || expected == nil {
			return nil, errors.New("expected_updated_at must be a timestamp string")
		}
		if *expected != "" {
			ts, err := time.Parse(time.RFC3339Nano, *expected)
			if err != nil || ts.UTC().Format(time.RFC3339Nano) != *expected {
				return nil, errors.New("provide the returned working_draft.updated_at timestamp verbatim")
			}
		} else if t.method != "PATCH" {
			return nil, errors.New("an empty expected_updated_at is valid only when creating a working draft")
		}
		conditions = []string{*expected}
	}
	if raw, ok := args["data"]; ok {
		var input map[string]json.RawMessage
		if json.Unmarshal(raw, &input) != nil || input == nil {
			return nil, errors.New("data must be an object")
		}
		return c.request(ctx, t.method, path, "application/json", bytes.NewReader(raw), conditions...)
	}
	return c.request(ctx, t.method, path, "", nil, conditions...)
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Serve runs one stdio connection. Stdout is reserved for protocol messages.
func Serve(ctx context.Context, in io.Reader, out io.Writer, base, token, version string) error {
	c, err := newClient(base, token)
	if err != nil {
		return err
	}
	input := bufio.NewScanner(in)
	input.Buffer(make([]byte, 4096), maxMessage)
	output := json.NewEncoder(out)
	negotiated, initialized := false, false
	for input.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		req := rpcRequest{}
		rpc := rpcResponse{JSONRPC: "2.0"}
		if err := json.Unmarshal(input.Bytes(), &req); err != nil {
			rpc.Error = &rpcError{-32700, "Parse error"}
		} else if req.JSONRPC != "2.0" || req.Method == "" {
			rpc.ID = req.ID
			rpc.Error = &rpcError{-32600, "Invalid request"}
		} else if len(req.ID) == 0 {
			if req.Method == "notifications/initialized" && negotiated {
				initialized = true
			}
			continue
		} else {
			rpc.ID = req.ID
			rpc.Result, rpc.Error = c.handle(ctx, req, version, initialized)
			if req.Method == "initialize" && rpc.Error == nil {
				negotiated = true
			}
		}
		if err := output.Encode(rpc); err != nil {
			return err
		}
	}
	return input.Err()
}

func (c client) handle(ctx context.Context, req rpcRequest, version string, initialized bool) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if json.Unmarshal(req.Params, &params) != nil || params.ProtocolVersion == "" {
			return nil, &rpcError{-32602, "Invalid initialization parameters"}
		}
		negotiated := protocolVersion
		if slices.Contains([]string{"2024-11-05", "2025-03-26", "2025-06-18", protocolVersion}, params.ProtocolVersion) {
			negotiated = params.ProtocolVersion
		}
		return schema{
			"protocolVersion": negotiated,
			"capabilities":    schema{"tools": schema{}},
			"serverInfo":      schema{"name": "PocketPress", "version": version},
		}, nil
	case "ping":
		return schema{}, nil
	}
	if !initialized {
		return nil, &rpcError{-32002, "Initialize the MCP connection first"}
	}
	switch req.Method {
	case "tools/list":
		raw, err := c.request(ctx, "GET", "/capabilities", "", nil)
		if err != nil {
			return nil, &rpcError{-32000, err.Error()}
		}
		var capabilities struct {
			Scopes []string `json:"scopes"`
		}
		if err := json.Unmarshal(raw, &capabilities); err != nil {
			return nil, &rpcError{-32000, "Invalid Agent API capabilities"}
		}
		available := []tool{}
		for _, t := range tools {
			if slices.Contains(capabilities.Scopes, t.scope) {
				available = append(available, t)
			}
		}
		return schema{"tools": available}, nil
	case "tools/call":
		var params struct {
			Name      string                     `json:"name"`
			Arguments map[string]json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal(req.Params, &params) != nil {
			return nil, &rpcError{-32602, "Invalid tool arguments"}
		}
		for _, t := range tools {
			if t.Name != params.Name {
				continue
			}
			raw, err := c.call(ctx, t, params.Arguments)
			if err != nil {
				return schema{"isError": true, "content": []schema{{"type": "text", "text": err.Error()}}}, nil
			}
			return schema{"content": []schema{{"type": "text", "text": string(raw)}}, "structuredContent": raw}, nil
		}
		return nil, &rpcError{-32602, "Unknown PocketPress tool"}
	default:
		return nil, &rpcError{-32601, "Method not found"}
	}
}
