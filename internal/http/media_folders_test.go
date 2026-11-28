package http

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"slices"
	"testing"
)

const folderAPI = "/api/admin/v1/media-folders"
const mediaAPI = "/api/admin/v1/media"

func folderResponse(t *testing.T, resp *http.Response, want int) map[string]any {
	t.Helper()
	raw, m := readJSON(t, resp)
	if resp.StatusCode != want {
		t.Fatalf("%s %s returned %d, expected %d: %s", resp.Request.Method, resp.Request.URL.Path, resp.StatusCode, want, raw)
	}
	return m
}

func folderError(t *testing.T, resp *http.Response, want int, code string) {
	t.Helper()
	if got := errorCode(t, folderResponse(t, resp, want)); got != code {
		t.Fatalf("%s %s error = %q, want %q", resp.Request.Method, resp.Request.URL.Path, got, code)
	}
}

func createFolderViaHTTP(t *testing.T, env *testEnv, client *http.Client, name, parent string) string {
	t.Helper()
	reply := folderResponse(t, env.doWith(t, client, http.MethodPost, folderAPI, map[string]string{"name": name, "parent_id": parent}), http.StatusCreated)
	folder, ok := reply["folder"].(map[string]any)
	if !ok || folder["name"] != name || folder["parent_id"] != parent {
		t.Fatalf("created folder = %v, want name %q, parent %q", reply, name, parent)
	}
	id, _ := folder["id"].(string)
	if id == "" {
		t.Fatal("created folder has no ID")
	}
	return id
}

func TestMediaFolderTreeAndPermissions(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	editor := env.newEditorClient(t, "media-editor@example.com")
	anon := &http.Client{}
	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, folderAPI, nil},
		{http.MethodPost, folderAPI, map[string]string{"name": "Private"}},
		{http.MethodPatch, folderAPI + "/example", map[string]string{"name": "Private"}},
		{http.MethodDelete, folderAPI + "/example", nil},
		{http.MethodPut, mediaAPI + "/example/folder", map[string]string{"folder_id": ""}},
	} {
		folderError(t, env.doWith(t, anon, tc.method, tc.path, tc.body), 401, "unauthorized")
	}
	a := createFolderViaHTTP(t, env, env.client, "Campaigns", "")
	b := createFolderViaHTTP(t, env, editor, "Archive", "")
	child := createFolderViaHTTP(t, env, editor, "Screens", a)
	leaf := createFolderViaHTTP(t, env, editor, "Hero", child)
	twin := createFolderViaHTTP(t, env, editor, "Screens", b)
	update := func(id string, fields map[string]string) *http.Response {
		return env.doWith(t, editor, http.MethodPatch, folderAPI+"/"+id, fields)
	}
	folderError(t, env.do(t, http.MethodPost, folderAPI, map[string]string{"name": "campaigns"}), 409, "folder_exists")
	folderError(t, env.do(t, http.MethodPost, folderAPI, map[string]string{"name": "Screens", "parent_id": a}), 409, "folder_exists")
	folderError(t, env.do(t, http.MethodPost, folderAPI, map[string]string{"name": "Orphan", "parent_id": "missing"}), 404, "not_found")
	folderError(t, update(child, map[string]string{"parent_id": b}), 409, "folder_exists")
	folderError(t, update(a, map[string]string{"parent_id": leaf}), 400, "validation_failed")
	folderError(t, update(child, map[string]string{"parent_id": child}), 400, "validation_failed")
	folderError(t, update(leaf, map[string]string{"parent_id": "missing"}), 404, "not_found")
	folderError(t, env.doWith(t, editor, http.MethodDelete, folderAPI+"/"+child, nil), 409, "folder_not_empty")
	folderResponse(t, env.doWith(t, editor, http.MethodDelete, folderAPI+"/"+twin, nil), 204)
	moved := folderResponse(t, update(child, map[string]string{"name": "Visuals", "parent_id": b}), 200)["folder"].(map[string]any)
	if moved["id"] != child || moved["name"] != "Visuals" || moved["parent_id"] != b {
		t.Fatalf("renamed and moved folder = %v", moved)
	}
	folderResponse(t, update(child, map[string]string{"parent_id": ""}), 200)
	list := folderResponse(t, env.doWith(t, editor, http.MethodGet, folderAPI, nil), 200)["folders"].([]any)
	if len(list) != 4 {
		t.Fatalf("listed %d folders, want 4", len(list))
	}
	byID := map[string]map[string]any{}
	for _, entry := range list {
		f := entry.(map[string]any)
		byID[f["id"].(string)] = f
	}
	if byID[child]["name"] != "Visuals" || byID[child]["parent_id"] != "" || byID[leaf]["parent_id"] != child || byID[a]["parent_id"] != "" {
		t.Fatalf("hierarchy after moving subtree = %v", byID)
	}
	folderResponse(t, env.doWith(t, editor, http.MethodDelete, folderAPI+"/"+leaf, nil), 204)
	folderResponse(t, env.doWith(t, editor, http.MethodDelete, folderAPI+"/"+child, nil), 204)
	folderError(t, env.doWith(t, editor, http.MethodDelete, folderAPI+"/"+child, nil), 404, "not_found")
}

func uploadToFolder(t *testing.T, env *testEnv, client *http.Client, filename, folderID string, data []byte) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	part, err := form.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := form.WriteField("folder_id", folderID); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, env.srv.URL+mediaAPI, &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestMediaFolderUploadMoveAndListing(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	editor := env.newEditorClient(t, "file-editor@example.com")
	parent := createFolderViaHTTP(t, env, editor, "Art", "")
	child := createFolderViaHTTP(t, env, editor, "Portraits", parent)
	image := pngBytes(t)
	loose := env.createMedia(t, "original-root.png", image)
	rootID := loose["id"].(string)
	reply := folderResponse(t, uploadToFolder(t, env, editor, "portrait.png", child, image), 201)
	portrait := reply["media"].(map[string]any)
	id := portrait["id"].(string)
	url := portrait["url"].(string)
	if portrait["folder_id"] != child {
		t.Fatalf("uploaded media has wrong folder: %v", portrait)
	}
	assertList := func(query string, expected ...string) {
		t.Helper()
		r := folderResponse(t, env.doWith(t, editor, http.MethodGet, mediaAPI+query, nil), 200)
		var got []string
		for _, entry := range r["media"].([]any) {
			got = append(got, entry.(map[string]any)["id"].(string))
		}
		slices.Sort(got)
		slices.Sort(expected)
		if !slices.Equal(got, expected) || r["meta"].(map[string]any)["total_items"] != float64(len(expected)) {
			t.Fatalf("media%s = %v, want ids %v with matching pagination", query, r, expected)
		}
	}
	assertList("", rootID, id)
	assertList("?folder_id=", rootID)
	assertList("?folder_id=" + parent)
	assertList("?folder_id="+child, id)
	assertList("?folder_id=" + child + "&search=original")
	folderError(t, uploadToFolder(t, env, editor, "orphan.png", "missing", image), 404, "not_found")
	assertList("", rootID, id)
	folderError(t, env.doWith(t, editor, http.MethodDelete, folderAPI+"/"+child, nil), 409, "folder_not_empty")
	alt := "Portrait in profile"
	folderResponse(t, env.doWith(t, editor, http.MethodPatch, mediaAPI+"/"+id, map[string]string{"alt": alt}), 200)
	move := func(body map[string]string) *http.Response {
		return env.doWith(t, editor, http.MethodPut, mediaAPI+"/"+id+"/folder", body)
	}
	folderError(t, move(map[string]string{}), 400, "validation_failed")
	folderError(t, move(map[string]string{"folder_id": "missing"}), 404, "not_found")
	assertList("?folder_id="+child, id)
	for _, target := range []string{parent, ""} {
		media := folderResponse(t, move(map[string]string{"folder_id": target}), 200)["media"].(map[string]any)
		folderID, _ := media["folder_id"].(string) // Root assets retain the original response shape.
		if media["id"] != id || folderID != target || media["url"] != url || media["alt"] != alt {
			t.Fatalf("move to %q changed asset identity or description: %v", target, media)
		}
	}
	assertList("?folder_id=", rootID, id)
	assertList("?folder_id=" + child)
	folderResponse(t, move(map[string]string{"folder_id": parent}), 200)
	assertList("?folder_id=", rootID)
	assertList("?folder_id="+parent, id)
	assertList("", rootID, id)
	folderResponse(t, env.doWith(t, editor, http.MethodDelete, folderAPI+"/"+child, nil), 204)
	// The old public URL remains accessible with no session even after the
	// folder moves and the original folder is deleted.
	resp, err := http.Get(env.srv.URL + url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	contents, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != 200 || !bytes.Equal(contents, image) {
		t.Fatalf("public bytes at original URL changed: status %d, error %v", resp.StatusCode, err)
	}
}
