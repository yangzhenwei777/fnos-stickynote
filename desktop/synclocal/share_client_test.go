package synclocal

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestShareClientLifecycle(t *testing.T) {
	var (
		gotAuth   string
		gotAllow  bool
		gotRevoke bool
	)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/shares":
			_, _ = w.Write([]byte(`{"shares":[{"id":12,"note_id":5,"note_title":"测试笔记","token":"tok123","allow_attachment_download":false,"expires_at":"2027-01-01T00:00:00Z"}]}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/shares/12":
			var body struct {
				Allow bool `json:"allow_attachment_download"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			gotAllow = body.Allow
			_, _ = w.Write([]byte(`{"id":12,"allow_attachment_download":true}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/shares/12":
			gotRevoke = true
			_, _ = w.Write([]byte(`{"message":"已撤销"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/notes/by-sync/sync-note-1/share":
			_, _ = w.Write([]byte(`{"id":21,"token":"tok-sync-21","allow_attachment_download":true}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/notes/by-sync/sync-note-1/shares":
			_, _ = w.Write([]byte(`{"shares":[{"id":21,"token":"tok-sync-21"}]}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/notes/by-sync/sync-note-1/shares/21":
			_, _ = w.Write([]byte(`{"message":"已撤销"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	cl := NewClient(ts.URL, "tok-abc", "dev-1")
	items, err := cl.ListUserShares()
	if err != nil || len(items) != 1 || gotAuth != "Bearer tok-abc" {
		t.Fatalf("ListUserShares len=%d auth=%q err=%v", len(items), gotAuth, err)
	}
	res, err := cl.UpdateUserShare(12, true)
	if err != nil || !gotAllow || res["allow_attachment_download"] != true {
		t.Fatalf("UpdateUserShare res=%v err=%v", res, err)
	}
	if err := cl.RevokeUserShare(12); err != nil || !gotRevoke {
		t.Fatalf("RevokeUserShare err=%v revoked=%v", err, gotRevoke)
	}
	created, err := cl.CreateNoteShareBySyncID("sync-note-1", 7, true)
	if err != nil || created["token"] != "tok-sync-21" {
		t.Fatalf("CreateNoteShareBySyncID res=%v err=%v", created, err)
	}
	noteShares, err := cl.ListNoteSharesBySyncID("sync-note-1")
	if err != nil || len(noteShares) != 1 {
		t.Fatalf("ListNoteSharesBySyncID len=%d err=%v", len(noteShares), err)
	}
	if err := cl.RevokeNoteShareBySyncID("sync-note-1", 21); err != nil {
		t.Fatalf("RevokeNoteShareBySyncID err=%v", err)
	}
}
