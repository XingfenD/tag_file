package api

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/XingfenD/tag_file/internal/app"
	"github.com/XingfenD/tag_file/internal/model"
	"github.com/XingfenD/tag_file/internal/testdb"
	"github.com/gin-gonic/gin"
)

// newWorkspaceEngine builds the API over an explicit workspace, the way the
// binary does when --source points somewhere other than the process directory.
func newWorkspaceEngine(t *testing.T) (*gin.Engine, string) {
	t.Helper()
	ws := t.TempDir()
	testDB = testdb.New(t)
	a := app.New(testDB, app.WithWorkspace(ws, filepath.Join(ws, ".tagfile")))
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewRouter(a.Category, a.Tag, a.File, a.Search, a.Config, a.Export, a.AI).RegisterRoutes(r.Group("/api"))
	return r, ws
}

// Raw preview reads the workspace file, not a file of the same name under the
// process working directory.
func TestFileRawServesFromTheWorkspace(t *testing.T) {
	r, ws := newWorkspaceEngine(t)
	if err := os.MkdirAll(filepath.Join(ws, "media"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ws, "media", "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	f := model.File{FilePath: "media/a.txt", FileName: "a.txt", FileSize: 5, FileType: "text/plain"}
	mustCreate(t, testDB, &f)

	code, _ := doRawRequest(t, r, "/api/files/raw/1")
	if code != 200 {
		t.Fatalf("raw status = %d, want 200 from the injected workspace", code)
	}
}

func doRawRequest(t *testing.T, r *gin.Engine, target string) (int, string) {
	t.Helper()
	return doRequestRaw(t, r, httptest.NewRequest(http.MethodGet, target, nil))
}

func doRequestRaw(t *testing.T, r *gin.Engine, req *http.Request) (int, string) {
	t.Helper()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code, w.Body.String()
}

func newRequestWithBody(target, contentType string, body *bytes.Buffer) *http.Request {
	req := httptest.NewRequest(http.MethodPost, target, body)
	req.Header.Set("Content-Type", contentType)
	return req
}

// An uploaded file lands in the workspace, not in the process directory.
func TestImportUploadWritesIntoTheWorkspace(t *testing.T) {
	r, ws := newWorkspaceEngine(t)
	t.Chdir(t.TempDir())

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "pic.jpg")
	if err != nil {
		t.Fatalf("form file: %v", err)
	}
	if _, err := part.Write([]byte("jpeg-bytes")); err != nil {
		t.Fatalf("write part: %v", err)
	}
	mw.Close()

	code, msg := doRequestRaw(t, r, newRequestWithBody("/api/files/import", mw.FormDataContentType(), &body))
	if code != 200 {
		t.Fatalf("import status = %d body=%s, want 200", code, msg)
	}
	if _, err := os.Stat(filepath.Join(ws, "pic.jpg")); err != nil {
		t.Errorf("uploaded file not in the workspace: %v", err)
	}
	if _, err := os.Stat("pic.jpg"); err == nil {
		t.Error("uploaded file landed in the process working directory")
	}
}

// A blank upload filename is a client error, not a conflict, and must not leave
// a staged file behind.
func TestImportUploadRejectsBlankFilename(t *testing.T) {
	r, ws := newWorkspaceEngine(t)

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "")
	if err != nil {
		t.Fatalf("form file: %v", err)
	}
	if _, err := part.Write([]byte("x")); err != nil {
		t.Fatalf("write part: %v", err)
	}
	mw.Close()

	code, msg := doRequestRaw(t, r, newRequestWithBody("/api/files/import", mw.FormDataContentType(), &body))
	if code != http.StatusBadRequest {
		t.Fatalf("import status = %d body=%s, want 400", code, msg)
	}
	entries, err := os.ReadDir(ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("blank upload left files behind: %v", entries)
	}
}
