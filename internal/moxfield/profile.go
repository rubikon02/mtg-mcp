package moxfield

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/nathanmartins/mtg-mcp/internal/httpx"
)

const (
	// DefaultUsersBaseURL serves Moxfield public user profiles (`v1/users/{username}`).
	DefaultUsersBaseURL = "https://api2.moxfield.com/v1/users"
	// DefaultBookmarksBaseURL serves Moxfield public bookmark lists (`v1/bookmarks/{listId}`).
	DefaultBookmarksBaseURL = "https://api2.moxfield.com/v1/bookmarks"
)

var (
	validUsernameRx = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,40}$`)
	validListIDRx   = regexp.MustCompile(`^[A-Za-z0-9]{3,20}$`)
	bioListURLRx    = regexp.MustCompile(`https?://(?:www\.)?moxfield\.com/lists/([A-Za-z0-9]+)(?:-([A-Za-z0-9_-]+))?/?`)
	listURLParseRx  = regexp.MustCompile(`^https?://(?:www\.)?moxfield\.com/lists/([A-Za-z0-9]+)(?:-[A-Za-z0-9_-]+)?/?(?:\?.*)?$`)
	rawListIDRx     = regexp.MustCompile(`^([A-Za-z0-9]+)(?:-[A-Za-z0-9_-]+)?$`)
)

// BioList represents a Moxfield bookmark list link parsed from a user's bio or provided manually.
type BioList struct {
	Label  string `json:"label"`
	ListID string `json:"listId"`
	URL    string `json:"url"`
}

// ProfileListInfo summarizes one fetched bookmark list.
type ProfileListInfo struct {
	Label     string `json:"label"`
	ListID    string `json:"listId"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	DeckCount int    `json:"deckCount"`
}

// ProfileDeck represents a deduplicated deck from a user's Moxfield bio lists or public search.
type ProfileDeck struct {
	PublicID        string   `json:"publicId"`
	Name            string   `json:"name"`
	Format          string   `json:"format"`
	PublicURL       string   `json:"publicUrl"`
	Commander       string   `json:"commander,omitempty"`
	Commanders      []string `json:"commanders"`
	Colors          []string `json:"colors"`
	ColorIdentity   []string `json:"colorIdentity"`
	Bracket         *int     `json:"bracket,omitempty"`
	Hubs            []string `json:"hubs"`
	Status          string   `json:"status"`
	ListID          string   `json:"listId,omitempty"`
	LastUpdatedAt   string   `json:"lastUpdatedAtUtc,omitempty"`
	MainboardCount  int      `json:"mainboardCount,omitempty"`
	MaybeboardCount int      `json:"maybeboardCount,omitempty"`
}

// RosterSummaryItem is a compact AI-friendly entry representing one deck in the user's collection.
type RosterSummaryItem struct {
	Name      string   `json:"name"`
	PublicID  string   `json:"publicId"`
	Commander string   `json:"commander"`
	Colors    []string `json:"colors"`
	Status    string   `json:"status"`
	Bracket   *int     `json:"bracket,omitempty"`
	Hubs      []string `json:"hubs"`
}

// UserProfile aggregates a user's Moxfield bio lists, deduplicated decks, and compact roster summary.
type UserProfile struct {
	Username      string              `json:"username"`
	DisplayName   string              `json:"displayName,omitempty"`
	Bio           string              `json:"bio"`
	Lists         []ProfileListInfo   `json:"lists"`
	Decks         []ProfileDeck       `json:"decks"`
	RosterSummary []RosterSummaryItem `json:"rosterSummary"`
}

type rawUserResp struct {
	UserName    string `json:"userName"`
	DisplayName string `json:"displayName"`
	Profile     string `json:"profile"`
}

type rawListDeck struct {
	PublicID        string   `json:"publicId"`
	Name            string   `json:"name"`
	Format          string   `json:"format"`
	PublicURL       string   `json:"publicUrl"`
	MainboardCount  int      `json:"mainboardCount"`
	MaybeboardCount int      `json:"maybeboardCount"`
	Bracket         *int     `json:"bracket"`
	UserBracket     *int     `json:"userBracket"`
	AutoBracket     *int     `json:"autoBracket"`
	Colors          []string `json:"colors"`
	ColorIdentity   []string `json:"colorIdentity"`
	HubNames        []string `json:"hubNames"`
	LastUpdatedAt   string   `json:"lastUpdatedAtUtc"`
	Commanders      []struct {
		Name string `json:"name"`
	} `json:"commanders"`
}

type rawBookmarkResp struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	DeckCount int    `json:"deckCount"`
	Decks     struct {
		TotalPages int `json:"totalPages"`
		Data       []struct {
			Deck *rawListDeck `json:"deck"`
		} `json:"data"`
	} `json:"decks"`
}

type rawBookmarkPageResp struct {
	Data []struct {
		Deck *rawListDeck `json:"deck"`
	} `json:"data"`
}

type rawProfileSearchResp struct {
	Data []rawListDeck `json:"data"`
}

// IsValidUsername validates a Moxfield username against SSRF/path traversal.
func IsValidUsername(username string) bool {
	return validUsernameRx.MatchString(strings.TrimSpace(username))
}

// ParseListURLOrID extracts the canonical API list ID (prefix before `-`) from a Moxfield list URL or ID.
// Moxfield's `v1/bookmarks/{id}` endpoint rejects slugged IDs like `B39gQ-playing` with HTTP 404.
func ParseListURLOrID(input string) (listID, cleanURL string, ok bool) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "", "", false
	}
	if m := listURLParseRx.FindStringSubmatch(trimmed); len(m) >= 2 {
		if validListIDRx.MatchString(m[1]) {
			u := strings.TrimRight(strings.Split(trimmed, "?")[0], "/")
			return m[1], u, true
		}
		return "", "", false
	}
	if m := rawListIDRx.FindStringSubmatch(trimmed); len(m) >= 2 {
		if validListIDRx.MatchString(m[1]) {
			return m[1], "https://moxfield.com/lists/" + trimmed, true
		}
	}
	return "", "", false
}

func humanizeSlug(slug string) string {
	slug = strings.Trim(slug, "-_")
	if slug == "" {
		return "List"
	}
	parts := strings.FieldsFunc(slug, func(r rune) bool { return r == '-' || r == '_' })
	for i, p := range parts {
		if p == "" {
			continue
		}
		runes := []rune(strings.ToLower(p))
		runes[0] = unicode.ToUpper(runes[0])
		parts[i] = string(runes)
	}
	return strings.Join(parts, " ")
}

func cleanBioLabel(prefix, slug string) string {
	s := strings.TrimSpace(prefix)
	s = strings.TrimLeft(s, "-*•> ")
	s = strings.NewReplacer("*", "", "_", "", "`", "", "~", "").Replace(s)
	s = strings.TrimRight(s, ":–—-| ")
	s = strings.TrimSpace(s)
	if len(s) >= 2 && len(s) <= 40 {
		return s
	}
	return humanizeSlug(slug)
}

// ParseBioLists extracts labeled Moxfield bookmark lists from profile bio text.
func ParseBioLists(bio string) []BioList {
	if strings.TrimSpace(bio) == "" {
		return nil
	}
	var out []BioList
	seen := make(map[string]bool)
	for _, line := range strings.Split(bio, "\n") {
		matches := bioListURLRx.FindAllStringSubmatchIndex(line, -1)
		prevEnd := 0
		for _, idx := range matches {
			rawURL := strings.TrimRight(line[idx[0]:idx[1]], "/")
			listID := line[idx[2]:idx[3]]
			slug := ""
			if idx[4] >= 0 && idx[5] >= 0 {
				slug = line[idx[4]:idx[5]]
			}
			if validListIDRx.MatchString(listID) && !seen[listID] {
				seen[listID] = true
				prefix := line[prevEnd:idx[0]]
				out = append(out, BioList{
					Label:  cleanBioLabel(prefix, slug),
					ListID: listID,
					URL:    rawURL,
				})
			}
			prevEnd = idx[1]
		}
	}
	return out
}

func (c *Client) usersBaseURL() string {
	if c.UsersBaseURL != "" {
		return strings.TrimRight(c.UsersBaseURL, "/")
	}
	return DefaultUsersBaseURL
}

func (c *Client) bookmarksBaseURL() string {
	if c.BookmarksBaseURL != "" {
		return strings.TrimRight(c.BookmarksBaseURL, "/")
	}
	return DefaultBookmarksBaseURL
}

func mapRawDeck(d *rawListDeck, status, listID string) ProfileDeck {
	var commanders []string
	for _, cmd := range d.Commanders {
		if n := strings.TrimSpace(cmd.Name); n != "" {
			commanders = append(commanders, n)
		}
	}
	primaryCmd := ""
	if len(commanders) > 0 {
		primaryCmd = commanders[0]
	}
	bracket := d.UserBracket
	if bracket == nil {
		bracket = d.Bracket
	}
	if bracket == nil {
		bracket = d.AutoBracket
	}
	colors := d.Colors
	ci := d.ColorIdentity
	if len(colors) == 0 {
		colors = ci
	}
	publicURL := d.PublicURL
	if publicURL == "" {
		publicURL = "https://moxfield.com/decks/" + d.PublicID
	}
	return ProfileDeck{
		PublicID:        d.PublicID,
		Name:            d.Name,
		Format:          d.Format,
		PublicURL:       publicURL,
		Commander:       primaryCmd,
		Commanders:      commanders,
		Colors:          colors,
		ColorIdentity:   ci,
		Bracket:         bracket,
		Hubs:            d.HubNames,
		Status:          status,
		ListID:          listID,
		LastUpdatedAt:   d.LastUpdatedAt,
		MainboardCount:  d.MainboardCount,
		MaybeboardCount: d.MaybeboardCount,
	}
}

func (c *Client) fetchBookmarkList(ctx context.Context, listID string) (string, int, []rawListDeck, error) {
	reqURL := fmt.Sprintf("%s/%s", c.bookmarksBaseURL(), url.PathEscape(listID))
	var resp rawBookmarkResp
	if err := httpx.GetJSON(ctx, httpx.APIClient(), reqURL, apiSource, &resp); err != nil {
		return "", 0, nil, err
	}
	var decks []rawListDeck
	for _, item := range resp.Decks.Data {
		if item.Deck != nil && item.Deck.PublicID != "" {
			decks = append(decks, *item.Deck)
		}
	}
	maxPages := min(resp.Decks.TotalPages, 5)
	for page := 2; page <= maxPages; page++ {
		pageURL := fmt.Sprintf("%s/%s/decks?pageNumber=%d&pageSize=25", c.bookmarksBaseURL(), url.PathEscape(listID), page)
		var pResp rawBookmarkPageResp
		if err := httpx.GetJSON(ctx, httpx.APIClient(), pageURL, apiSource, &pResp); err != nil {
			break
		}
		for _, item := range pResp.Data {
			if item.Deck != nil && item.Deck.PublicID != "" {
				decks = append(decks, *item.Deck)
			}
		}
	}
	return resp.Name, resp.DeckCount, decks, nil
}

// GetUserProfile fetches a Moxfield user's bio, parses bookmark lists, merges extra lists and
// public search results, deduplicates by publicId, and produces a compact RosterSummary.
func (c *Client) GetUserProfile(ctx context.Context, username string, extraLists []string) (*UserProfile, error) {
	cleanUser := strings.TrimSpace(username)
	if !IsValidUsername(cleanUser) {
		return nil, fmt.Errorf("invalid Moxfield username %q", username)
	}

	userURL := fmt.Sprintf("%s/%s", c.usersBaseURL(), url.PathEscape(cleanUser))
	var userResp rawUserResp
	if err := httpx.GetJSON(ctx, httpx.APIClient(), userURL, apiSource, &userResp); err != nil {
		return nil, err
	}

	targets := ParseBioLists(userResp.Profile)
	seenLists := make(map[string]bool)
	for _, t := range targets {
		seenLists[t.ListID] = true
	}
	for _, raw := range extraLists {
		id, cleanURL, ok := ParseListURLOrID(raw)
		if ok && !seenLists[id] {
			seenLists[id] = true
			targets = append(targets, BioList{Label: id, ListID: id, URL: cleanURL})
		}
	}

	var lists []ProfileListInfo
	deckMap := make(map[string]ProfileDeck)
	var deckOrder []string

	merge := func(incoming ProfileDeck) {
		existing, exists := deckMap[incoming.PublicID]
		if !exists {
			deckMap[incoming.PublicID] = incoming
			deckOrder = append(deckOrder, incoming.PublicID)
			return
		}
		if len(existing.Commanders) == 0 && len(incoming.Commanders) > 0 {
			existing.Commanders = incoming.Commanders
			existing.Commander = incoming.Commander
		}
		if existing.Bracket == nil && incoming.Bracket != nil {
			existing.Bracket = incoming.Bracket
		}
		if len(existing.ColorIdentity) == 0 && len(incoming.ColorIdentity) > 0 {
			existing.ColorIdentity = incoming.ColorIdentity
		}
		if len(existing.Colors) == 0 && len(incoming.Colors) > 0 {
			existing.Colors = incoming.Colors
		}
		if len(existing.Hubs) == 0 && len(incoming.Hubs) > 0 {
			existing.Hubs = incoming.Hubs
		}
		deckMap[incoming.PublicID] = existing
	}

	for _, t := range targets {
		name, count, rawDecks, err := c.fetchBookmarkList(ctx, t.ListID)
		if err != nil {
			if httpx.HasStatus(err, http.StatusNotFound) {
				continue
			}
			continue
		}
		label := t.Label
		if label == "" || label == t.ListID {
			if name != "" {
				label = name
			}
		}
		lists = append(lists, ProfileListInfo{
			Label:     label,
			ListID:    t.ListID,
			Name:      name,
			URL:       t.URL,
			DeckCount: count,
		})
		for i := range rawDecks {
			merge(mapRawDeck(&rawDecks[i], label, t.ListID))
		}
	}

	// Merge public decks from search endpoint (v2/users/{name}/decks returns 404)
	searchURL := fmt.Sprintf("%s?authorUserNames=%s&pageSize=50&pageNumber=1", c.SearchURL, url.QueryEscape(cleanUser))
	var sResp rawProfileSearchResp
	if err := httpx.GetJSON(ctx, httpx.APIClient(), searchURL, apiSource, &sResp); err == nil {
		for i := range sResp.Data {
			if sResp.Data[i].PublicID != "" {
				merge(mapRawDeck(&sResp.Data[i], "Public", ""))
			}
		}
	}

	decks := make([]ProfileDeck, 0, len(deckOrder))
	summary := make([]RosterSummaryItem, 0, len(deckOrder))
	for _, id := range deckOrder {
		d := deckMap[id]
		decks = append(decks, d)
		cols := d.ColorIdentity
		if len(cols) == 0 {
			cols = d.Colors
		}
		hubs := d.Hubs
		if hubs == nil {
			hubs = []string{}
		}
		if cols == nil {
			cols = []string{}
		}
		summary = append(summary, RosterSummaryItem{
			Name:      d.Name,
			PublicID:  d.PublicID,
			Commander: d.Commander,
			Colors:    cols,
			Status:    d.Status,
			Bracket:   d.Bracket,
			Hubs:      hubs,
		})
	}

	displayName := userResp.DisplayName
	if displayName == "" {
		displayName = userResp.UserName
	}
	if displayName == "" {
		displayName = cleanUser
	}

	return &UserProfile{
		Username:      cleanUser,
		DisplayName:   displayName,
		Bio:           userResp.Profile,
		Lists:         lists,
		Decks:         decks,
		RosterSummary: summary,
	}, nil
}
