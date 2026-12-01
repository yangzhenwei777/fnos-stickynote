package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"

	"stickynote/app"
	"stickynote/auth"
	"stickynote/database"
	"stickynote/model"
)

func setupFolderLockExitsEnv(t *testing.T) (*gin.Engine, int64, int64, int64, int64, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	dbPath := filepath.Join(t.TempDir(), "flock_exits.db")
	if err := database.Init(dbPath, "2.6.7"); err != nil {
		t.Fatalf("database.Init: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	auth.Init("test-folder-lock-secret-key-32bytes!!")

	u, err := model.CreateUser("flockuser", "Pass1234!", "user", "q", "a")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	uid := u.ID
	f, err := app.NewServerFolderService().Create(uid, "SecretFolder")
	if err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}
	// Create an active note in the folder, and a share link BEFORE locking the folder.
	fid := *f.ID
	note, err := app.NewServerNoteService(1000).CreateNote(uid, "SecretNote", "<p>top-secret</p>", "", f.ID)
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	_, shareToken, err := model.CreateNoteShare(uid, note.ID, 7)
	if err != nil {
		t.Fatalf("CreateNoteShare: %v", err)
	}
	// Create a second note in the same folder and soft-delete it to test trash exits.
	trashedInLocked, err := app.NewServerNoteService(1000).CreateNote(uid, "TrashedSecret", "<p>trashed</p>", "", f.ID)
	if err != nil {
		t.Fatalf("CreateNote trashed: %v", err)
	}
	if err := app.NewServerNoteService(0).DeleteNote(trashedInLocked.ID, uid); err != nil {
		t.Fatalf("DeleteNote: %v", err)
	}
	// Create a normal trashed note outside locked folder.
	trashedUnlocked, err := app.NewServerNoteService(1000).CreateNote(uid, "TrashedPublic", "<p>pub</p>", "", nil)
	if err != nil {
		t.Fatalf("CreateNote pub: %v", err)
	}
	if err := app.NewServerNoteService(0).DeleteNote(trashedUnlocked.ID, uid); err != nil {
		t.Fatalf("DeleteNote pub: %v", err)
	}

	// Lock the folder.
	if _, err := app.NewServerFolderService().Encrypt(fid, uid, "FolderPass1!", "FolderPass1!"); err != nil {
		t.Fatalf("EncryptFolder: %v", err)
	}

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("userID", uid)
		c.Set("username", "flockuser")
		c.Set("tokenVersion", int64(0))
		c.Next()
	})
	r.PUT("/api/notes/:id/folder", MoveNoteToFolder)
	r.POST("/api/notes/:id/copy", CopyNoteToFolder)
	r.PUT("/api/notes/:id", UpdateNote)
	r.DELETE("/api/notes/:id", DeleteNote)
	r.POST("/api/notes/batch-delete", BatchDeleteNotes)
	r.POST("/api/notes/:id/encrypt", EncryptNote)
	r.DELETE("/api/notes/:id/encrypt", DecryptNote)
	r.POST("/api/notes/:id/verify-encrypt", VerifyEncrypt)
	r.PUT("/api/folders/:id", UpdateFolder)
	r.POST("/api/notes/:id/restore", RestoreNote)
	r.DELETE("/api/notes/:id/permanent", PermanentDeleteNote)
	r.DELETE("/api/trash/notes", EmptyTrash)
	r.GET("/api/share/:token", GetSharedNote)
	return r, uid, fid, note.ID, trashedInLocked.ID, shareToken
}

func doJSONReq(r *gin.Engine, method, path string, body any, grant string) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if grant != "" {
		req.Header.Set("X-Folder-Grants", grant)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestFolderLock_AllExitsBlockedWithoutGrant(t *testing.T) {
	r, uid, fid, noteID, trashedLockedID, shareToken := setupFolderLockExitsEnv(t)

	cases := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{"copy", "POST", fmt.Sprintf("/api/notes/%d/copy", noteID), map[string]any{"folder_id": 0}},
		{"move", "PUT", fmt.Sprintf("/api/notes/%d/folder", noteID), map[string]any{"folder_id": 0}},
		{"update", "PUT", fmt.Sprintf("/api/notes/%d", noteID), map[string]any{"title": "hacked", "content": "<p>x</p>", "version": 1}},
		{"delete", "DELETE", fmt.Sprintf("/api/notes/%d", noteID), nil},
		{"batch_delete", "POST", "/api/notes/batch-delete", map[string]any{"ids": []int64{noteID}}},
		{"encrypt", "POST", fmt.Sprintf("/api/notes/%d/encrypt", noteID), map[string]any{"password": "pw1", "confirm_password": "pw1"}},
		{"decrypt", "DELETE", fmt.Sprintf("/api/notes/%d/encrypt", noteID), map[string]any{"password": "pw1"}},
		{"verify_encrypt", "POST", fmt.Sprintf("/api/notes/%d/verify-encrypt", noteID), map[string]any{"password": "pw1"}},
		{"update_folder_rename", "PUT", fmt.Sprintf("/api/folders/%d", fid), map[string]any{"name": "Renamed"}},
		{"update_folder_position", "PUT", fmt.Sprintf("/api/folders/%d", fid), map[string]any{"position": "top"}},
		{"restore_trashed", "POST", fmt.Sprintf("/api/notes/%d/restore", trashedLockedID), nil},
		{"perm_delete_trashed", "DELETE", fmt.Sprintf("/api/notes/%d/permanent", trashedLockedID), nil},
	}

	for _, tc := range cases {
		w := doJSONReq(r, tc.method, tc.path, tc.body, "")
		if w.Code != http.StatusLocked {
			t.Errorf("%s: expected 423 Locked, got %d (%s)", tc.name, w.Code, w.Body.String())
		}
	}

	// Public share link to note inside locked folder must fail with 404.
	wShare := doJSONReq(r, "GET", "/api/share/"+shareToken, nil, "")
	if wShare.Code != http.StatusNotFound {
		t.Errorf("share of note in locked folder: expected 404, got %d (%s)", wShare.Code, wShare.Body.String())
	}

	// EmptyTrash without grant must delete ONLY the unlocked trashed note, keeping trashedLockedID intact!
	wEmpty := doJSONReq(r, "DELETE", "/api/trash/notes", nil, "")
	if wEmpty.Code != http.StatusOK {
		t.Fatalf("EmptyTrash: expected 200, got %d (%s)", wEmpty.Code, wEmpty.Body.String())
	}
	var resp struct {
		Deleted int `json:"deleted"`
	}
	_ = json.Unmarshal(wEmpty.Body.Bytes(), &resp)
	if resp.Deleted != 1 {
		t.Fatalf("EmptyTrash must delete only 1 unlocked trashed note, got %d", resp.Deleted)
	}
	var stillThere int
	_ = database.DB.QueryRow(`SELECT COUNT(*) FROM notes WHERE id = ? AND user_id = ?`, trashedLockedID, uid).Scan(&stillThere)
	if stillThere != 1 {
		t.Fatalf("locked folder's trashed note was deleted by EmptyTrash!")
	}

	// Now issue a valid folder grant and verify copy & rename succeed!
	_, _, hash, _, err := model.GetFolderEncryptInfo(fid, uid)
	if err != nil {
		t.Fatalf("GetFolderEncryptInfo: %v", err)
	}
	grant, _, err := auth.SignFolderGrant(uid, fid, 0, model.FolderFingerprint(hash))
	if err != nil {
		t.Fatalf("SignFolderGrant: %v", err)
	}
	wCopyOK := doJSONReq(r, "POST", fmt.Sprintf("/api/notes/%d/copy", noteID), map[string]any{"folder_id": 0}, grant)
	if wCopyOK.Code != http.StatusCreated {
		t.Errorf("copy with grant: expected 201, got %d (%s)", wCopyOK.Code, wCopyOK.Body.String())
	}
	wRenameOK := doJSONReq(r, "PUT", fmt.Sprintf("/api/folders/%d", fid), map[string]any{"name": "UnlockedRename"}, grant)
	if wRenameOK.Code != http.StatusOK {
		t.Errorf("rename with grant: expected 200, got %d (%s)", wRenameOK.Code, wRenameOK.Body.String())
	}
}
