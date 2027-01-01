// Package mtgserver implements the MTG Commander MCP tools and resources on top of the
// upstream API clients.
package mtgserver

import (
	"context"
	"fmt"
	"os"

	"github.com/BlueMonday/go-scryfall"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/nathanmartins/mtg-mcp/internal/archidekt"
	"github.com/nathanmartins/mtg-mcp/internal/deckmath"
	"github.com/nathanmartins/mtg-mcp/internal/edhrec"
	"github.com/nathanmartins/mtg-mcp/internal/mlmodel"
	"github.com/nathanmartins/mtg-mcp/internal/moxfield"
	"github.com/nathanmartins/mtg-mcp/internal/recommander"
	"github.com/nathanmartins/mtg-mcp/internal/rules"
	"github.com/nathanmartins/mtg-mcp/internal/workspace"
)

const (
	maxSearchLimit               = 50
	defaultSplitLimit            = 2
	maxPageSize                  = 100
	deckValidationBasicCardCount = 99
	deckValidationCommanderCount = 100
	cardSortOrderName            = "name"
	defaultFormat                = "commander"
	paramCommander               = "commander"
	paramName                    = "name"
	paramLanguage                = "language"
	paramSize                    = "size"
	paramSet                     = "set"
	paramCollectorNumber         = "collector_number"
	paramFace                    = "face"
	paramTheme                   = "theme"
	paramPriceTier               = "price_tier"
	faceFront                    = "front"
	faceBack                     = "back"
	defaultCardImageLanguage     = "en"
	defaultCardImageSize         = imageSizeNormal
	mimeTypeTextPlain            = "text/plain"
	heuristicsResourceURI        = "commander://deckbuilding-heuristics"
)

// Config configures optional local paths and remote sync for ML artifacts and Agent Workspace.
type Config struct {
	MLArtifactsDir string
	WorkspaceDir   string
	AppURL         string
	SyncToken      string
	MirrorDir      string
}

// DefaultConfig reads MTG_MCP_* and remote sync env vars with portable relative defaults.
func DefaultConfig() Config {
	mlDir := os.Getenv("MTG_MCP_ML_ARTIFACTS_DIR")
	if mlDir == "" {
		mlDir = mlmodel.DefaultArtifactsDir
	}
	wsDir := os.Getenv("MTG_MCP_WORKSPACE_DIR")
	if wsDir == "" {
		wsDir = workspace.DefaultWorkspaceDir
	}
	return Config{
		MLArtifactsDir: mlDir,
		WorkspaceDir:   wsDir,
		AppURL:         os.Getenv("MTG_APP_URL"),
		SyncToken:      os.Getenv("MTG_SYNC_TOKEN"),
		MirrorDir:      os.Getenv("MTG_MIRROR_DIR"),
	}
}

// Server wraps the MCP server with MTG-specific functionality.
// New wires it to the production API clients; tests swap in clients pointed at httptest servers.
type Server struct {
	scryfallClient *scryfall.Client
	moxfield       *moxfield.Client
	archidekt      *archidekt.Client
	edhrec         *edhrec.Client
	recommander    *recommander.Client
	rules          *rules.Cache
	mlModel        *mlmodel.Store
	workspace      *workspace.Store
	// fetchExchangeRate and fetchImage reach the currency API and the card image CDN. New
	// wires the live implementations; tests substitute stubs.
	fetchExchangeRate func(ctx context.Context) (float64, error)
	fetchImage        func(ctx context.Context, rawURL string) ([]byte, error)
}

// New creates a new MTG Commander MCP server using DefaultConfig.
func New() (*Server, error) {
	return NewWithConfig(DefaultConfig())
}

// NewWithConfig creates a new MTG Commander MCP server with custom local artifact/workspace paths.
func NewWithConfig(cfg Config) (*Server, error) {
	client, err := newScryfallClient()
	if err != nil {
		return nil, fmt.Errorf("failed to create Scryfall client: %w", err)
	}

	return &Server{
		scryfallClient: client,
		moxfield:       moxfield.NewClient(),
		archidekt:      archidekt.NewClient(),
		edhrec:         edhrec.NewClient(),
		recommander:    recommander.NewClient(),
		rules:          &rules.Cache{},
		mlModel:        mlmodel.NewStore(cfg.MLArtifactsDir),
		workspace: workspace.NewRemoteStore(cfg.WorkspaceDir, workspace.RemoteConfig{
			AppURL:    cfg.AppURL,
			SyncToken: cfg.SyncToken,
			MirrorDir: cfg.MirrorDir,
		}),

		fetchExchangeRate: getUSDToBRLRate,
		fetchImage:        fetchCardImageBytes,
	}, nil
}

// Register adds every MTG tool and resource to mcpServer.
func (s *Server) Register(mcpServer *server.MCPServer) {
	s.registerTools(mcpServer)
	s.registerResources(mcpServer)
}

// registerTools registers all MCP tools.
func (s *Server) registerTools(mcpServer *server.MCPServer) {
	// Tool 1: Search Cards
	searchCardsTool := mcp.NewTool(
		"search_cards",
		mcp.WithDescription(
			"[Scryfall] Search for Magic: The Gathering cards by name, type, color, or other criteria using Scryfall search syntax",
		),
		mcp.WithString("query",
			mcp.Required(),
			mcp.Description("Search query (e.g., 'sol ring', 'c:blue type:creature', 'commander')"),
		),
		mcp.WithNumber("limit",
			mcp.Description("Maximum number of results to return (default: 10, max: 50)"),
		),
	)
	mcpServer.AddTool(searchCardsTool, s.handleSearchCards)

	// Tool 2: Get Card Details
	cardDetailsTool := mcp.NewTool(
		"get_card_details",
		mcp.WithDescription(
			"[Scryfall] Get detailed information about a specific Magic: The Gathering card including rules text, mana cost, type, and more",
		),
		mcp.WithString(paramName,
			mcp.Required(),
			mcp.Description("Exact or fuzzy card name (e.g., 'Lightning Bolt', 'Mana Crypt')"),
		),
	)
	mcpServer.AddTool(cardDetailsTool, s.handleGetCardDetails)

	// Tool 3: Check Commander Legality
	legalityTool := mcp.NewTool(
		"check_commander_legality",
		mcp.WithDescription(
			"[Scryfall] Check if a card is legal in Commander format and get its legality status across all formats",
		),
		mcp.WithString(paramName,
			mcp.Required(),
			mcp.Description("Card name to check legality"),
		),
	)
	mcpServer.AddTool(legalityTool, s.handleCheckLegality)

	// Tool 4: Get Card Rulings
	rulingsTool := mcp.NewTool("get_card_rulings",
		mcp.WithDescription("[Scryfall] Get official rulings and clarifications for a Magic: The Gathering card"),
		mcp.WithString(paramName,
			mcp.Required(),
			mcp.Description("Card name to get rulings for"),
		),
	)
	mcpServer.AddTool(rulingsTool, s.handleGetRulings)

	// Tool 5: Get Card Price
	priceTool := mcp.NewTool(
		"get_card_price",
		mcp.WithDescription(
			"[Scryfall] Get current pricing for a Magic: The Gathering card in USD, EUR, and BRL (Brazilian Real via conversion)",
		),
		mcp.WithString(paramName,
			mcp.Required(),
			mcp.Description("Card name to get pricing for"),
		),
		mcp.WithString(paramSet,
			mcp.Description("Specific set code (optional, e.g., 'MH2', 'CMR')"),
		),
	)
	mcpServer.AddTool(priceTool, s.handleGetPrice)

	// Tool 6: Get Banned List
	bannedListTool := mcp.NewTool("get_banned_list",
		mcp.WithDescription("[Scryfall] Get the current list of cards banned in Commander format"),
	)
	mcpServer.AddTool(bannedListTool, s.handleGetBannedList)

	// Tool 7: Validate Deck
	validateDeckTool := mcp.NewTool(
		"validate_deck",
		mcp.WithDescription(
			"[Scryfall] Validate a Commander deck for format legality (100 cards, singleton, color identity, banned cards)",
		),
		mcp.WithString(paramCommander,
			mcp.Required(),
			mcp.Description("Commander card name"),
		),
		mcp.WithString(
			"decklist",
			mcp.Required(),
			mcp.Description(
				"Decklist as JSON array of card names or newline-separated card names with quantities (e.g., '1 Sol Ring')",
			),
		),
	)
	mcpServer.AddTool(validateDeckTool, s.handleValidateDeck)

	// Tool 8: Get Moxfield Deck
	moxfieldDeckTool := mcp.NewTool(
		"get_moxfield_deck",
		mcp.WithDescription(
			"[Moxfield] Fetch a deck from Moxfield by URL or deck ID, includes full decklist, metadata, and statistics",
		),
		mcp.WithString("deck_id",
			mcp.Required(),
			mcp.Description("Moxfield deck ID or full URL (e.g., 'abc123' or 'https://www.moxfield.com/decks/abc123')"),
		),
	)
	mcpServer.AddTool(moxfieldDeckTool, s.handleGetMoxfieldDeck)

	// Tool 9: Get User Decks from Moxfield
	moxfieldUserDecksTool := mcp.NewTool("get_moxfield_user_decks",
		mcp.WithDescription("[Moxfield] Get a list of decks for a specific Moxfield user"),
		mcp.WithString("username",
			mcp.Required(),
			mcp.Description("Moxfield username"),
		),
		mcp.WithNumber("page_size",
			mcp.Description("Number of decks to return (default: 20, max: 100)"),
		),
	)
	mcpServer.AddTool(moxfieldUserDecksTool, s.handleGetMoxfieldUserDecks)

	// Tool 9b: Get Moxfield User Profile (Bio Lists + Roster Summary)
	moxfieldUserProfileTool := mcp.NewTool("get_moxfield_user_profile",
		mcp.WithDescription("[Moxfield] Fetch a user's profile bio lists (Playing/Brewing/On Hold), deduplicated public decks, and a compact roster-summary JSON for lightweight AI context."),
		mcp.WithString("username",
			mcp.Required(),
			mcp.Description("Moxfield username"),
		),
		mcp.WithString("lists",
			mcp.Description("Optional comma-separated extra Moxfield list URLs or IDs for users without bio lists"),
		),
	)
	mcpServer.AddTool(moxfieldUserProfileTool, s.handleGetMoxfieldUserProfile)

	// Tool 10: Search Moxfield Decks
	searchMoxfieldDecksTool := mcp.NewTool(
		"search_moxfield_decks",
		mcp.WithDescription(
			"[Moxfield] Search Moxfield for decks built around a commander, with pagination and sorting",
		),
		mcp.WithString(paramCommander,
			mcp.Required(),
			mcp.Description("Commander card name (e.g., 'Atraxa, Praetors' Voice')"),
		),
		mcp.WithString("format",
			mcp.Description("MTG format to filter by (default: 'commander')"),
		),
		mcp.WithString("sort",
			mcp.Description(fmt.Sprintf("Sort field: %s (default: %s)", moxfield.SortValues(), searchSortDefault)),
		),
		mcp.WithString("sort_direction",
			mcp.Description("Sort direction: asc or desc (default: desc)"),
		),
		mcp.WithNumber("page",
			mcp.Description(
				"1-based page of candidate decks searched (default: 1). Moxfield cannot filter by "+
					"commander, so a page may verify no decks while a later page verifies many.",
			),
		),
		mcp.WithNumber("limit",
			mcp.Description("Verified decks per page (default: 10, max: 20 — the per-call verification budget)"),
		),
	)
	mcpServer.AddTool(searchMoxfieldDecksTool, s.handleSearchMoxfieldDecks)

	s.registerCardImageTool(mcpServer)
	s.registerArchidektTools(mcpServer)
	s.registerRulesTools(mcpServer)
	s.registerEDHRECTools(mcpServer)
	s.registerRecommanderTools(mcpServer)
	s.registerDeckMathTools(mcpServer)
	s.registerMLTools(mcpServer)
	s.registerEvalTools(mcpServer)
	s.registerWorkspaceTools(mcpServer)
}

// registerCardImageTool registers the get_card_image tool and binds it to the
// ui://mtg-card MCP Apps widget via the tool's _meta.ui (split out of registerTools
// to keep it within the funlen limit).
func (s *Server) registerCardImageTool(mcpServer *server.MCPServer) {
	// Tool 13: Get Card Image
	cardImageTool := mcp.NewTool(
		"get_card_image",
		mcp.WithDescription(
			"[Scryfall] Get the image of a Magic: The Gathering card, preferring the requested language and "+
				"falling back to English. Returns the image inline plus its direct URL.",
		),
		mcp.WithString(paramName,
			mcp.Required(),
			mcp.Description("Exact or fuzzy card name (e.g., 'Sol Ring', 'Delver of Secrets')"),
		),
		mcp.WithString(paramLanguage,
			mcp.Description(
				"ISO 639-1 language code for the printing (e.g., 'it', 'fr', 'de', 'ja'). "+
					"Defaults to 'en'; falls back to English when no localized printing exists.",
			),
		),
		mcp.WithString(paramSize,
			mcp.Description(
				"Image size/format: small, normal (default), large, png, art_crop, or border_crop.",
			),
		),
		mcp.WithString(paramSet,
			mcp.Description(
				"Set code to pick a specific edition's printing (e.g., 'mh2', 'c21'). "+
					"Falls back to the default printing when the card is not in that set.",
			),
		),
		mcp.WithString(paramCollectorNumber,
			mcp.Description(
				"Collector number to pin the exact printing/variant within the set (requires set; "+
					"e.g., '263'). Falls back to the default printing when not found.",
			),
		),
		mcp.WithString(paramFace,
			mcp.Description(
				"For double-faced cards, which face to return: 'front' or 'back' (default: all faces).",
			),
		),
	)
	// Associate the tool with its MCP Apps widget at registration (the spec binds UI
	// via the tool's _meta.ui, enabling the host to prefetch the resource).
	cardImageTool.Meta = mcp.NewMetaFromMap(map[string]any{
		metaKeyUI: map[string]any{metaKeyResourceURI: cardImageWidgetURI},
	})
	mcpServer.AddTool(cardImageTool, s.handleGetCardImage)
}

// registerArchidektTools registers Archidekt-related MCP tools (split out to keep registerTools within length limits).
func (s *Server) registerArchidektTools(mcpServer *server.MCPServer) {
	// Tool 14: Get Archidekt Deck
	archidektDeckTool := mcp.NewTool(
		"get_archidekt_deck",
		mcp.WithDescription(
			"[Archidekt] Fetch a deck from Archidekt by URL or numeric deck ID, includes full decklist and metadata",
		),
		mcp.WithString("deck_id",
			mcp.Required(),
			mcp.Description("Archidekt deck ID or full URL (e.g., '12345' or 'https://archidekt.com/decks/12345')"),
		),
		mcp.WithBoolean(
			"lands_only",
			mcp.Description(
				"If true, return only the land cards. Useful for landbase comparisons without fetching the full decklist.",
			),
		),
	)
	mcpServer.AddTool(archidektDeckTool, s.handleGetArchidektDeck)

	// Tool 15: Get Archidekt User Decks
	archidektUserDecksTool := mcp.NewTool(
		"get_archidekt_user_decks",
		mcp.WithDescription("[Archidekt] Get a list of public decks for a specific Archidekt user"),
		mcp.WithString("username",
			mcp.Required(),
			mcp.Description("Archidekt username"),
		),
		mcp.WithNumber("page",
			mcp.Description("Page number for pagination (default: 1)"),
		),
	)
	mcpServer.AddTool(archidektUserDecksTool, s.handleGetArchidektUserDecks)

	// Tool 16: Search Archidekt Decks
	searchArchidektDecksTool := mcp.NewTool(
		"search_archidekt_decks",
		mcp.WithDescription(
			"[Archidekt] Search public Commander decks on Archidekt by commander name, with pagination and sorting",
		),
		mcp.WithString(paramCommander,
			mcp.Required(),
			mcp.Description("Commander card name (e.g., 'Atraxa, Praetors' Voice')"),
		),
		mcp.WithNumber("bracket",
			mcp.Description("Filter by EDH bracket (1–4). Omit to return all brackets."),
		),
		mcp.WithString("sort",
			mcp.Description(fmt.Sprintf("Sort field: %s (default: %s)", archidekt.SortValues(), searchSortDefault)),
		),
		mcp.WithString("sort_direction",
			mcp.Description("Sort direction: asc or desc (default: desc)"),
		),
		mcp.WithNumber("page",
			mcp.Description("1-based result page (default: 1)"),
		),
		mcp.WithNumber("limit",
			mcp.Description("Decks per page (default: 10, max: 60)"),
		),
		mcp.WithString("colors",
			mcp.Description("Filter by colour identity letters, e.g. 'WU' (accepted: W, U, B, R, G)"),
		),
		mcp.WithNumber("deck_size",
			mcp.Description("Filter by exact deck card count, e.g. 99"),
		),
		mcp.WithString("author",
			mcp.Description("Filter by Archidekt username"),
		),
		mcp.WithString(paramName,
			mcp.Description("Filter by deck-name substring"),
		),
	)
	mcpServer.AddTool(searchArchidektDecksTool, s.handleSearchArchidektDecks)
}

// registerRulesTools registers Comprehensive Rules lookup tools.
func (s *Server) registerRulesTools(mcpServer *server.MCPServer) {
	// Tool 17: Get Rule
	getRuleTool := mcp.NewTool(
		"get_rule",
		mcp.WithDescription("[Rules] Get a specific Comprehensive Rule by number (e.g. '702.19'); includes its subrules"),
		mcp.WithString("rule",
			mcp.Required(),
			mcp.Description("Rule number, e.g. '702.19' or a subrule like '702.19a'"),
		),
	)
	mcpServer.AddTool(getRuleTool, s.handleGetRule)

	// Tool 18: Search Rules
	searchRulesTool := mcp.NewTool(
		"search_rules",
		mcp.WithDescription("[Rules] Search the Comprehensive Rules text by keyword"),
		mcp.WithString("keyword",
			mcp.Required(),
			mcp.Description("Keyword or phrase to search for"),
		),
		mcp.WithNumber("limit",
			mcp.Description("Max results (default: 10, max: 20)"),
		),
	)
	mcpServer.AddTool(searchRulesTool, s.handleSearchRules)

	// Tool 19: Get Glossary Term
	glossaryTool := mcp.NewTool(
		"get_glossary_term",
		mcp.WithDescription("[Rules] Get a Comprehensive Rules glossary definition by term"),
		mcp.WithString("term",
			mcp.Required(),
			mcp.Description("Glossary term, e.g. 'Trample'"),
		),
	)
	mcpServer.AddTool(glossaryTool, s.handleGetGlossaryTerm)
}

// registerEDHRECTools registers the EDHREC-backed MCP tools (split out of registerTools to keep
// it within the funlen limit).
func (s *Server) registerEDHRECTools(mcpServer *server.MCPServer) {
	// Tool 11: Get EDHREC Recommendations
	edhrecRecommendationsTool := mcp.NewTool(
		"get_edhrec_recommendations",
		mcp.WithDescription(
			"[EDHREC] Get EDHREC card recommendations for a specific commander, including high synergy cards, top cards, and statistics",
		),
		mcp.WithString(paramCommander,
			mcp.Required(),
			mcp.Description("Commander card name (e.g., 'Atraxa, Praetors Voice')"),
		),
		mcp.WithString(paramTheme,
			mcp.Description(
				"EDHREC theme slug for this commander (e.g., 'infect', 'plus-1-plus-1-counters'). "+
					"Call without a theme first: the response lists the available theme slugs.",
			),
		),
		mcp.WithString(paramPriceTier,
			mcp.Enum(edhrec.PriceTierBudget, edhrec.PriceTierExpensive),
			mcp.Description("Restrict recommendations to a price tier: 'budget' or 'expensive'"),
		),
		mcp.WithNumber("limit",
			mcp.Description("Maximum cards to show per category (default: 10, 0 for no limit)"),
		),
	)
	mcpServer.AddTool(edhrecRecommendationsTool, s.handleGetEDHRECRecommendations)

	// Tool 12: Get EDHREC Combos
	edhrecCombosTool := mcp.NewTool("get_edhrec_combos",
		mcp.WithDescription("[EDHREC] Get popular card combos for a color combination from EDHREC"),
		mcp.WithString(
			"colors",
			mcp.Required(),
			mcp.Description(
				"Color combination as WUBRG letters in any order ('wu' for Azorius, 'wubrg' for five-color, "+
					"'c' for colorless) or an EDHREC name such as 'azorius', 'esper' or 'yore-tiller'",
			),
		),
		mcp.WithNumber("limit",
			mcp.Description("Maximum combos to show (default: 10, 0 for no limit)"),
		),
	)
	mcpServer.AddTool(edhrecCombosTool, s.handleGetEDHRECCombos)

	// Tool 20: Get EDHREC Set Cards
	edhrecSetCardsTool := mcp.NewTool(
		"get_edhrec_set_cards",
		mcp.WithDescription(
			"[EDHREC] Get the Commander-relevant cards of a Magic set from EDHREC: the new commanders the set "+
				"introduced with their deck counts, and the set's cards with the share of eligible "+
				"decks playing them",
		),
		mcp.WithString(paramSet,
			mcp.Required(),
			mcp.Description(
				"Short set code, lowercase (e.g., 'rna', 'c21', 'blb'). Full set names are not accepted.",
			),
		),
		mcp.WithNumber("limit",
			mcp.Description("Maximum cards to show per list (default: 25, 0 for no limit)"),
		),
	)
	mcpServer.AddTool(edhrecSetCardsTool, s.handleGetEDHRECSetCards)
}

// registerRecommanderTools registers the Recommander-backed MCP tools.
func (s *Server) registerRecommanderTools(mcpServer *server.MCPServer) {
	recommanderTool := mcp.NewTool(
		"get_recommander_recommendations",
		mcp.WithDescription(
			"[Recommander] Get machine-learning Commander card recommendations from Recommander (https://recommander.cards/api/), "+
				"powered by matrix factorization over community decklists. Supports commander names, partial decklists, "+
				"or direct Moxfield deck URLs/IDs.",
		),
		mcp.WithString(paramCommander,
			mcp.Description("Main commander name (e.g., 'Atraxa, Praetors\\' Voice'). Required unless moxfield_deck_id is provided."),
		),
		mcp.WithString("partner",
			mcp.Description("Optional partner commander name."),
		),
		mcp.WithString("moxfield_deck_id",
			mcp.Description("Optional Moxfield deck URL or public ID to contextualize recommendations using that deck's full card list."),
		),
		mcp.WithNumber("limit",
			mcp.Description("Maximum number of recommendations to return (default: 20, max: 200)."),
		),
		mcp.WithString("source",
			mcp.Description("Candidate card pool: 'color_identity' (default), 'all', or 'set'."),
		),
		mcp.WithString("source_param",
			mcp.Description("Parameter for candidate source: e.g. set code like 'fdn' when source is 'set', or color identity letters like 'WU'."),
		),
	)
	mcpServer.AddTool(recommanderTool, s.handleGetRecommanderRecommendations)
}

// registerResources registers MCP resources.
func (s *Server) registerResources(mcpServer *server.MCPServer) {
	// Resource 1: Commander Rules
	rulesResource := mcp.NewResource(
		"commander://rules",
		"Commander Format Rules",
		mcp.WithResourceDescription("Official Commander format rules and deck construction guidelines"),
		mcp.WithMIMEType(mimeTypeTextPlain),
	)
	mcpServer.AddResource(rulesResource, s.handleCommanderRules)

	// Resource 2: Banned List Resource
	bannedResource := mcp.NewResource(
		"commander://banned-list",
		"Commander Banned List",
		mcp.WithResourceDescription("Current list of cards banned in Commander format"),
		mcp.WithMIMEType("application/json"),
	)
	mcpServer.AddResource(bannedResource, s.handleBannedListResource)

	// Resource 3: Comprehensive Rules (full text, fetched from WotC)
	comprehensiveResource := mcp.NewResource(
		"rules://comprehensive",
		"Magic Comprehensive Rules",
		mcp.WithResourceDescription("Full official Magic: The Gathering Comprehensive Rules (large)"),
		mcp.WithMIMEType(mimeTypeTextPlain),
	)
	mcpServer.AddResource(comprehensiveResource, s.handleComprehensiveRulesResource)

	// Card image widget: a fixed MCP Apps resource. get_card_image points
	// _meta.ui.resourceUri here (on the tool + result); per-card images arrive at the
	// widget as structuredContent via the host's ui/notifications/tool-result. MCP Apps
	// does not support resource templates, so this must be a concrete resource.
	cardImageResource := mcp.NewResource(
		cardImageWidgetURI,
		"MTG Card Image",
		mcp.WithResourceDescription("Inline card image widget rendered for get_card_image"),
		mcp.WithMIMEType(mimeMCPAppHTML),
	)
	mcpServer.AddResource(cardImageResource, s.handleCardImageUIResource)

	heuristicsResource := mcp.NewResource(
		heuristicsResourceURI,
		"Commander Deckbuilding Heuristics & Models",
		mcp.WithResourceDescription(
			"Reference for Frank Karsten land formula (with mandatory caveats), MDFC weights, "+
				"90% colored source tables, Dec 2026 Commander Brackets (1-5), and 12 ML style axes",
		),
		mcp.WithMIMEType(mimeTypeTextPlain),
	)
	mcpServer.AddResource(heuristicsResource, s.handleDeckbuildingHeuristics)
}

func (s *Server) registerDeckMathTools(mcpServer *server.MCPServer) {
	mcpServer.AddTool(mcp.NewTool(
		"optimizer_karsten_lands",
		mcp.WithDescription(
			"[Optimizer / Math] Calculate Frank Karsten's Commander land formula (31.42 + 3.13*avgMV - 0.28*earlyRampDraw) "+
				"in calculator mode OR full deck mode (Moxfield/Archidekt/decklist) with MDFC weights (0.74/0.38) "+
				"and effective MV overrides. "+deckmath.KarstenDisclaimer,
		),
		mcp.WithNumber("avg_mv", mcp.Description("Average mana value of non-land cards (calculator mode)")),
		mcp.WithNumber("cheap_ramp_draw_count", mcp.Description("Count of early consistent ramp/draw (calculator mode, or custom override in deck mode)")),
		mcp.WithNumber("regular_lands", mcp.Description("Standard lands count (optional, calculator mode)")),
		mcp.WithNumber("untapped_mdfc_count", mcp.Description("Untapped MDFC lands count, weight 0.74 (optional, calculator mode)")),
		mcp.WithNumber("tapped_mdfc_count", mcp.Description("Tapped MDFC lands count, weight 0.38 (optional, calculator mode)")),
		mcp.WithNumber("bounceland_count", mcp.Description("Ravnica bouncelands count, weight 1.0 (optional, calculator mode)")),
		mcp.WithString("moxfield_deck_id", mcp.Description("Moxfield deck URL or public ID (deck mode)")),
		mcp.WithString("archidekt_deck_id", mcp.Description("Archidekt deck URL or numeric ID (deck mode)")),
		mcp.WithString("decklist", mcp.Description("Decklist as text or JSON array (deck mode)")),
		mcp.WithString(paramCommander, mcp.Description("Commander name (optional with decklist)")),
		mcp.WithBoolean("use_effective_mv", mcp.Description("Apply effective MV overrides like Blasphemous Act -> 1 (default: true)")),
		mcp.WithString("effective_mv_overrides", mcp.Description("Optional JSON map of card name -> effective MV overrides")),
	), s.handleCalculateKarstenLands)

	mcpServer.AddTool(mcp.NewTool(
		"optimizer_mana_base",
		mcp.WithDescription("[Optimizer / Math] Analyze colored mana pips (strict vs proportional hybrid/Phyrexian), Karsten 90% source requirements (T1-T4+), direct vs conditional/Treasure sources, and land speed/group classification."),
		mcp.WithString("moxfield_deck_id", mcp.Description("Moxfield deck URL or public ID")),
		mcp.WithString("archidekt_deck_id", mcp.Description("Archidekt deck URL or numeric ID")),
		mcp.WithString("decklist", mcp.Description("Decklist as text or JSON array")),
		mcp.WithString(paramCommander, mcp.Description("Commander name (optional with decklist)")),
		mcp.WithString("colors", mcp.Description("Optional comma-separated color identity override, e.g. 'W,U,B'")),
	), s.handleAnalyzeManaBase)

	mcpServer.AddTool(mcp.NewTool(
		"optimizer_hypergeometric",
		mcp.WithDescription("[Optimizer / Math] Compute exact hypergeometric probabilities P(X=k) and P(X>=k), 7-card opening hand profile (2-4 lands, ramp, draw, playable hand), and turn-by-turn density comparison tables."),
		mcp.WithNumber("population", mcp.Description("Total library size N (default: 99, max: 250)")),
		mcp.WithNumber("successes", mcp.Description("Total successes K in library")),
		mcp.WithNumber("sample_size", mcp.Description("Cards drawn/seen n (default: 7)")),
		mcp.WithNumber("k", mcp.Description("Target count k (default: 1)")),
		mcp.WithNumber("lands_count", mcp.Description("Optional lands count for opening-hand profile")),
		mcp.WithNumber("ramp_count", mcp.Description("Optional ramp count for opening-hand profile")),
		mcp.WithNumber("draw_count", mcp.Description("Optional draw count for opening-hand profile")),
		mcp.WithString("density_counts", mcp.Description("Optional comma-separated package sizes, e.g. '8,10,12,14'")),
		mcp.WithString("density_turns", mcp.Description("Optional comma-separated turns, e.g. '1,2,3,4,5'")),
	), s.handleCalculateHypergeometric)

	mcpServer.AddTool(mcp.NewTool(
		"optimizer_opening_hands",
		mcp.WithDescription("[Optimizer / Math] Run a Monte Carlo simulation of 7-card opening hands with strategy presets (control, midrange, aggro, combo, custom) and London Mulligan free-mulligan keep rate."),
		mcp.WithString("moxfield_deck_id", mcp.Description("Moxfield deck URL or public ID")),
		mcp.WithString("archidekt_deck_id", mcp.Description("Archidekt deck URL or numeric ID")),
		mcp.WithString("decklist", mcp.Description("Decklist as text or JSON array")),
		mcp.WithString(paramCommander, mcp.Description("Commander name (optional with decklist)")),
		mcp.WithString("preset", mcp.Description("Strategy preset: control, midrange (default), aggro, combo, custom")),
		mcp.WithNumber("min_lands", mcp.Description("Override minimum lands")),
		mcp.WithNumber("max_lands", mcp.Description("Override maximum lands")),
		mcp.WithNumber("min_ramp", mcp.Description("Override minimum ramp pieces")),
		mcp.WithNumber("min_draw", mcp.Description("Override minimum draw pieces")),
		mcp.WithNumber("min_interaction", mcp.Description("Override minimum interaction pieces")),
		mcp.WithNumber("iterations", mcp.Description("Number of hands to simulate (default: 10000, max: 50000)")),
		mcp.WithNumber("seed", mcp.Description("Optional deterministic PRNG seed (0 = random)")),
	), s.handleSimulateOpeningHands)
}

func (s *Server) registerMLTools(mcpServer *server.MCPServer) {
	mcpServer.AddTool(mcp.NewTool(
		"optimizer_ml_next_commanders",
		mcp.WithDescription("[Optimizer / Local ML] Recommend next Commanders using lazy-loaded 64D embeddings (3700+ commanders), 12 style steering weights (-2.0 to +2.0), portfolio novelty/contrast, continuous bracket fit, color filters, and proxy mode. Standalone Go, no Python required."),
		mcp.WithString("current_commanders", mcp.Description("Comma-separated current commanders (excluded & used for novelty contrast)")),
		mcp.WithString("style_steering", mcp.Description("Optional JSON object of style axis -> weight (-2.0 to +2.0), e.g. '{\"spellslinger\": 1.5, \"stax_hatebears\": -1.0}'")),
		mcp.WithNumber("novelty_weight", mcp.Description("Weight for contrast vs current commanders (default: 0.4)")),
		mcp.WithNumber("target_bracket", mcp.Description("Continuous target bracket 1.0-5.0 (default: 2.5)")),
		mcp.WithString("color_mode", mcp.Description("Color preference mode: any (default), different_colors, exact_colors, include_colors")),
		mcp.WithString("colors", mcp.Description("Comma-separated target colors for exact_colors/include_colors, e.g. 'U,R'")),
		mcp.WithBoolean("allow_proxies", mcp.Description("If true, disables price penalties")),
		mcp.WithNumber("limit", mcp.Description("Max recommendations (default: 10, max: 50)")),
	), s.handleRecommendNextCommanders)

	mcpServer.AddTool(mcp.NewTool(
		"optimizer_ml_similar_commanders",
		mcp.WithDescription("[Optimizer / Local ML] Find mechanically similar (or most contrasting) commanders in 64D embedding space with Cardmarket EUR pricing and archetype tags."),
		mcp.WithString(paramCommander, mcp.Required(), mcp.Description("Reference commander name")),
		mcp.WithString("mode", mcp.Description("'similar' (default) or 'contrast'")),
		mcp.WithString("colors", mcp.Description("Optional comma-separated exact color filter, e.g. 'W,B,R'")),
		mcp.WithNumber("limit", mcp.Description("Max results (default: 10, max: 50)")),
	), s.handleFindSimilarCommanders)

	mcpServer.AddTool(mcp.NewTool(
		"optimizer_ml_recommend_cards",
		mcp.WithDescription("[Optimizer / Local ML] Recommend Commander-legal cards using lazy-loaded 64D embeddings (32k+ cards) steered along 12 style axes, respecting color identity, current deck exclusions, continuous bracket fit, and proxy mode."),
		mcp.WithString(paramCommander, mcp.Description("Commander name (sets embedding anchor & color identity)")),
		mcp.WithString("moxfield_deck_id", mcp.Description("Optional Moxfield deck ID/URL to auto-load commander and exclude current cards")),
		mcp.WithString("decklist", mcp.Description("Optional decklist text of cards to exclude")),
		mcp.WithString("current_cards", mcp.Description("Optional comma-separated card names to exclude")),
		mcp.WithString("colors", mcp.Description("Optional comma-separated color identity override")),
		mcp.WithString("style_steering", mcp.Description("Optional JSON object of style axis -> weight (-2.0 to +2.0)")),
		mcp.WithNumber("target_bracket", mcp.Description("Continuous target bracket 1.0-5.0 (default: 2.5)")),
		mcp.WithBoolean("allow_proxies", mcp.Description("If true, disables price penalties")),
		mcp.WithNumber("limit", mcp.Description("Max recommendations (default: 20, max: 100)")),
	), s.handleRecommendCardsSteerable)

	mcpServer.AddTool(mcp.NewTool(
		"optimizer_strategy_dna",
		mcp.WithDescription("[Optimizer / Local ML] Compute a deck's Strategy DNA (primary/secondary archetypes across 17 categories, proactivity, threat visibility, board dependency, interaction style, signature cards) purely from card oracle text."),
		mcp.WithString("moxfield_deck_id", mcp.Description("Moxfield deck URL or public ID")),
		mcp.WithString("archidekt_deck_id", mcp.Description("Archidekt deck URL or numeric ID")),
		mcp.WithString("decklist", mcp.Description("Decklist as text or JSON array")),
		mcp.WithString(paramCommander, mcp.Description("Commander name (optional with decklist)")),
	), s.handleAnalyzeDeckStrategyDNA)
}

func (s *Server) registerEvalTools(mcpServer *server.MCPServer) {
	mcpServer.AddTool(mcp.NewTool(
		"optimizer_evaluate_bracket",
		mcp.WithDescription("[Optimizer / Eval] Evaluate a Commander deck against the Dec 14, 2026 WotC 5-tier Commander Bracket rules (Exhibition/Battlecruiser/Clash/High-Power/Unlimited), 59 official Game Changers, 12 Permanent Fast Mana GC, MLD, Extra Turns, and EDHREC combo detection."),
		mcp.WithString("moxfield_deck_id", mcp.Description("Moxfield deck URL or public ID")),
		mcp.WithString("archidekt_deck_id", mcp.Description("Archidekt deck URL or numeric ID")),
		mcp.WithString("decklist", mcp.Description("Decklist as text or JSON array")),
		mcp.WithString(paramCommander, mcp.Description("Commander name (optional with decklist)")),
		mcp.WithNumber("declared_bracket", mcp.Description("Optional declared bracket override (1-5)")),
		mcp.WithBoolean("check_combos", mcp.Description("Cross-check EDHREC combos for the deck's color identity (default: true)")),
	), s.handleEvaluateDeckBracket)

	mcpServer.AddTool(mcp.NewTool(
		"optimizer_deck_salt",
		mcp.WithDescription("[Optimizer / Eval] Compute EDHREC community Salt Score (total, average, tier: chill/seasoned/salty/toxic) and list the saltiest cards in the deck."),
		mcp.WithString("moxfield_deck_id", mcp.Description("Moxfield deck URL or public ID")),
		mcp.WithString("archidekt_deck_id", mcp.Description("Archidekt deck URL or numeric ID")),
		mcp.WithString("decklist", mcp.Description("Decklist as text or JSON array")),
		mcp.WithString(paramCommander, mcp.Description("Commander name (optional with decklist)")),
	), s.handleCalculateDeckSalt)

	mcpServer.AddTool(mcp.NewTool(
		"optimizer_compare_decks",
		mcp.WithDescription("[Optimizer / Eval] Compare two Commander decks (Moxfield, Archidekt, or decklist) returning similarity %, shared cards, unique cards grouped by type, and primer rationales."),
		mcp.WithString("deck_a_moxfield_deck_id", mcp.Description("Deck A Moxfield URL or public ID")),
		mcp.WithString("deck_a_archidekt_deck_id", mcp.Description("Deck A Archidekt URL or numeric ID")),
		mcp.WithString("deck_a_decklist", mcp.Description("Deck A decklist text/JSON")),
		mcp.WithString("deck_a_commander", mcp.Description("Deck A commander (optional with decklist)")),
		mcp.WithString("deck_b_moxfield_deck_id", mcp.Description("Deck B Moxfield URL or public ID")),
		mcp.WithString("deck_b_archidekt_deck_id", mcp.Description("Deck B Archidekt URL or numeric ID")),
		mcp.WithString("deck_b_decklist", mcp.Description("Deck B decklist text/JSON")),
		mcp.WithString("deck_b_commander", mcp.Description("Deck B commander (optional with decklist)")),
		mcp.WithBoolean("include_considering", mcp.Description("Include maybeboard/considering/sideboard cards (default: false)")),
	), s.handleCompareDecks)
}

func (s *Server) registerWorkspaceTools(mcpServer *server.MCPServer) {
	mcpServer.AddTool(mcp.NewTool(
		"optimizer_workspace_guide",
		mcp.WithDescription("[Optimizer / Workspace] Return the canonical MTG Deck Optimizer analysis.json authoring guide (mandatory [[Card Name]] hover links, interactive card_group blocks, metrics/qa/callout blocks, schema skeleton, and verification workflow). Call this BEFORE writing your first analysis."),
	), s.handleWorkspaceGuide)

	mcpServer.AddTool(mcp.NewTool(
		"optimizer_workspace_list",
		mcp.WithDescription("[Optimizer / Workspace] List deck analysis directories in the local Agent Workspace (default ./workspaces) or remote MTG_APP_URL when MTG_SYNC_TOKEN is set."),
	), s.handleListWorkspaceDecks)

	mcpServer.AddTool(mcp.NewTool(
		"optimizer_workspace_get",
		mcp.WithDescription("[Optimizer / Workspace] Read analysis.json (with schema warnings), analysis.md, user-selection.json, and available iterations for a workspace deck (local or remote)."),
		mcp.WithString("slug", mcp.Required(), mcp.Description("Deck folder slug in kebab-case")),
		mcp.WithString("iteration", mcp.Description("Iteration id (default: 'latest')")),
	), s.handleGetWorkspaceDeck)

	mcpServer.AddTool(mcp.NewTool(
		"optimizer_workspace_save",
		mcp.WithDescription("[Optimizer / Workspace] Validate and save analysis.json (and optional analysis.md) to local workspace or remote MTG_APP_URL (with optional MTG_MIRROR_DIR local backup). Call optimizer_workspace_guide first; ALWAYS wrap card mentions (especially non-deck cards) in [[Card Name]] and put recommended adds/cuts/swaps into interactive card_group blocks (never plain markdown bullets)."),
		mcp.WithString("slug", mcp.Required(), mcp.Description("Deck folder slug in kebab-case")),
		mcp.WithString("analysis_json", mcp.Required(), mcp.Description("Raw JSON content of analysis.json (version 1)")),
		mcp.WithString("analysis_md", mcp.Description("Optional Markdown narrative companion (analysis.md)")),
	), s.handleSaveWorkspaceAnalysis)

	mcpServer.AddTool(mcp.NewTool(
		"optimizer_workspace_validate",
		mcp.WithDescription("[Optimizer / Workspace] Validate an analysis.json payload against the mtg-deck-optimizer Agent Workspace schema and check formatting quality ([[Card Name]] links, card_group and metrics blocks). Call optimizer_workspace_guide for the canonical spec."),
		mcp.WithString("json", mcp.Required(), mcp.Description("Raw JSON content of analysis.json")),
	), s.handleValidateWorkspaceAnalysis)
}
