package moxfield

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseBioLists(t *testing.T) {
	t.Parallel()
	bio := `
Playing: https://moxfield.com/lists/B39gQ-playing

Brewing: https://moxfield.com/lists/OVXro-brewing

- **On Hold:** https://moxfield.com/lists/NDX2n-brewing-on-hold
`
	lists := ParseBioLists(bio)
	if len(lists) != 3 {
		t.Fatalf("len(lists) = %d, want 3: %+v", len(lists), lists)
	}
	if lists[0].Label != "Playing" || lists[0].ListID != "B39gQ" {
		t.Errorf("lists[0] = %+v, want Playing/B39gQ", lists[0])
	}
	if lists[1].Label != "Brewing" || lists[1].ListID != "OVXro" {
		t.Errorf("lists[1] = %+v, want Brewing/OVXro", lists[1])
	}
	if lists[2].Label != "On Hold" || lists[2].ListID != "NDX2n" {
		t.Errorf("lists[2] = %+v, want On Hold/NDX2n", lists[2])
	}
}

func TestParseListURLOrIDAndUsernameValidation(t *testing.T) {
	t.Parallel()
	id, _, ok := ParseListURLOrID("https://moxfield.com/lists/B39gQ-playing")
	if !ok || id != "B39gQ" {
		t.Fatalf("ParseListURLOrID got (%q, %v), want (B39gQ, true)", id, ok)
	}
	if _, _, ok := ParseListURLOrID("https://evil.com/lists/B39gQ"); ok {
		t.Error("expected evil domain to be rejected")
	}
	if !IsValidUsername("rubikon02") {
		t.Error("expected rubikon02 to be valid")
	}
	if IsValidUsername("../admin") {
		t.Error("expected traversal username to be rejected")
	}
}

func TestGetUserProfile(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/users/rubikon02", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"userName":"rubikon02","displayName":"rubikon02","profile":"Playing: https://moxfield.com/lists/B39gQ-playing"}`))
	})
	mux.HandleFunc("/v1/bookmarks/B39gQ", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"id":"B39gQ","name":"Playing","deckCount":1,"decks":{"totalPages":1,"data":[{"deck":{"publicId":"d1","name":"Marchesa Aikido","format":"commander","colorIdentity":["W","B","R"],"hubNames":["Aikido"],"bracket":3,"commanders":[{"name":"Queen Marchesa"}]}}]}}`))
	})
	mux.HandleFunc("/v2/decks/search", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"publicId":"d1","name":"Marchesa Aikido","format":"commander","colorIdentity":["W","B","R"]},{"publicId":"d2","name":"Octavia Tempo","format":"commander","colorIdentity":["U"]}]}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := &Client{
		BaseURL:          srv.URL + "/v2",
		SearchURL:        srv.URL + "/v2/decks/search",
		UsersBaseURL:     srv.URL + "/v1/users",
		BookmarksBaseURL: srv.URL + "/v1/bookmarks",
	}
	profile, err := c.GetUserProfile(context.Background(), "rubikon02", nil)
	if err != nil {
		t.Fatalf("GetUserProfile error: %v", err)
	}
	if len(profile.Decks) != 2 {
		t.Fatalf("len(Decks) = %d, want 2", len(profile.Decks))
	}
	if profile.Decks[0].Status != "Playing" || profile.Decks[0].Commander != "Queen Marchesa" {
		t.Errorf("deck[0] = %+v", profile.Decks[0])
	}
	if profile.Decks[1].Status != "Public" {
		t.Errorf("deck[1].Status = %q, want Public", profile.Decks[1].Status)
	}
	if len(profile.RosterSummary) != 2 {
		t.Fatalf("len(RosterSummary) = %d, want 2", len(profile.RosterSummary))
	}
}
