package workspace

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestRemoteModeAndMirrorBackup(t *testing.T) {
	t.Parallel()
	var gotAuth string
	var gotMethod string
	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotMethod = r.Method
		gotPath = r.URL.Path
		switch r.Method {
		case http.MethodGet:
			if r.URL.Path == "/api/workspace" {
				_, _ = w.Write([]byte(`{"success":true,"decks":[{"slug":"test-deck","deckName":"Test Deck","commander":"Octavia","moxfieldPublicId":"abc","cardItemCount":2,"iterationCount":1}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"success":true,"data":{"slug":"test-deck","activeIterationId":"latest","isArchived":false,"iterations":[{"id":"latest"}],"analysis":{"version":1}}}`))
		case http.MethodPut:
			var body map[string]any
			if err := json.UnmarshalRead(r.Body, &body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"success":true}`))
		}
	}))
	defer srv.Close()

	mirror := t.TempDir()
	store := NewRemoteStore(t.TempDir(), RemoteConfig{
		AppURL:    srv.URL,
		SyncToken: "mtg-aaaaa-bbbbb-ccccc-ddddd-eeeeee",
		MirrorDir: mirror,
	})
	if !store.IsRemote() {
		t.Fatal("expected IsRemote() == true")
	}

	decks, err := store.ListDecksCtx(context.Background())
	if err != nil {
		t.Fatalf("ListDecksCtx error: %v", err)
	}
	if len(decks) != 1 || decks[0].Slug != "test-deck" {
		t.Fatalf("unexpected decks: %+v", decks)
	}
	if gotAuth != "Bearer mtg-aaaaa-bbbbb-ccccc-ddddd-eeeeee" {
		t.Errorf("Authorization header = %q", gotAuth)
	}

	validJSON := `{"version":1,"iteration":{"id":"v1","number":1,"label":"V1 — Init"},"moxfieldPublicId":"abc","deckName":"Test Deck","commander":"Octavia","updatedAt":"2027-01-01","goal":{"archetype":"Tempo","summary":"Win"},"sections":[{"id":"s1","title":"S1","blocks":[{"type":"markdown","content":"Hi"}]}]}`
	if err := store.SaveAnalysis(context.Background(), "test-deck", validJSON, "# Hi"); err != nil {
		t.Fatalf("SaveAnalysis error: %v", err)
	}
	if gotMethod != http.MethodPut || gotPath != "/api/workspace/test-deck" {
		t.Errorf("unexpected PUT request: %s %s", gotMethod, gotPath)
	}
	if _, err := os.Stat(filepath.Join(mirror, "test-deck", "analysis.json")); err != nil {
		t.Errorf("expected mirrored analysis.json: %v", err)
	}
	if _, err := os.Stat(filepath.Join(mirror, "test-deck", "analysis.md")); err != nil {
		t.Errorf("expected mirrored analysis.md: %v", err)
	}
}
