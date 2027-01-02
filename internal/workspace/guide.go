package workspace

import (
	"encoding/json/v2"
	"strings"
)

// AnalysisAuthoringGuide is the canonical authoring guide returned by optimizer_workspace_guide.
// Keep it compact and actionable so every MCP client produces Octavia-grade Agent Workspace analyses.
const AnalysisAuthoringGuide = `# MTG Deck Optimizer — analysis.json Authoring Guide (v1)

Call this guide **before** drafting your first analysis and follow every rule below so the deck renders with interactive Scryfall card previews, checkboxes, metrics, and Q&A verdicts.

## 1. Verification Workflow (Zero Hallucinations)
Before writing ` + "`analysis.json`" + `:
1. Fetch the deck: ` + "`get_moxfield_deck`" + ` or ` + "`get_archidekt_deck`" + ` (preserve exact ` + "`moxfieldPublicId`" + ` and respect ` + "`authorTags`" + `).
2. Run math & evaluation tools:
   - ` + "`optimizer_evaluate_bracket`" + ` (Game Changers / bracket floor)
   - ` + "`optimizer_mana_base`" + ` / ` + "`optimizer_karsten_lands`" + ` (land target vs curve)
   - ` + "`optimizer_strategy_dna`" + ` (archetype tags & board dependency)
3. Pull card suggestions: ` + "`optimizer_ml_recommend_cards`" + `, ` + "`get_edhrec_recommendations`" + `, and targeted ` + "`search_cards`" + `.
4. Verify Oracle text, mana costs, legality, and live EUR prices with ` + "`get_card_details`" + `, ` + "`get_card_rulings`" + `, and ` + "`get_card_price`" + `. Never guess mana costs or prices from memory.
5. Check ` + "`optimizer_workspace_get`" + ` for any existing ` + "`user-selection.json`" + ` before starting V2+.
   - **Negative memory (` + "`dismissed`" + ` + ` + "`dismissedReasons`" + `):** Never re-suggest a card that appears in ` + "`dismissed`" + ` / ` + "`dismissedReasons`" + ` in subsequent iterations unless the user explicitly asks to reconsider it.
   - **Playtest feedback (` + "`playtestLogs`" + `):** Account for real table results (` + "`win|loss|draw|goldfish`" + `, ` + "`turnEnded`" + `, ` + "`mvpCards`" + `, ` + "`deadCards`" + `, ` + "`notes`" + `) before building V(N+1).
   - **Iteration metrics snapshot (` + "`metricsSnapshot`" + `):** Include ` + "`metricsSnapshot`" + ` (` + "`cardCount`" + `, ` + "`lands`" + `, ` + "`effectiveLands`" + `, ` + "`avgMv`" + `, ` + "`effectiveAvgMv`" + `, optional ` + "`priceEur`" + `, ` + "`saltScore`" + `, ` + "`bracket`" + `, ` + "`deckCards`" + `) so the UI renders the V1 -> V2 -> V3 timeline and exact iteration diffs.

## 2. Non-Negotiable Formatting Rules
- **Interactive card hover links (` + "`[[Card Name]]`" + `):** Wrap **EVERY** card mention in ` + "`markdown`" + `, ` + "`callout`" + `, ` + "`qa.answer`" + `, ` + "`table`" + `, and ` + "`card_group.items[].reason`" + ` using ` + "`[[Card Name]]`" + ` (or ` + "`[[Card Name|Label]]`" + `). This is **mandatory for cards outside the deck** so Scryfall hover previews work in the UI.
- **Interactive ` + "`card_group`" + ` blocks (NO plain bullet lists for recommendations):** Put ALL recommended additions, cuts, swaps, keeps, explores, and traps into ` + "`card_group`" + ` blocks with checkboxes, priority badges, ` + "`reason`" + `, ` + "`tags`" + `, ` + "`pros`" + `, and ` + "`cons`" + `. Never list swaps/adds/cuts only as Markdown bullets.
- **Exact Moxfield ` + "`authorTags`" + ` on every new/swapped card:** Inspect the deck's existing Moxfield tags (` + "`authorTags`" + ` from ` + "`get_moxfield_deck`" + `) and populate ` + "`card_group.items[].tags`" + ` with **exact matching tag names** (e.g. ` + "`[\"Card Advantage\", \"Graveyard Fill\"]`" + `). Bulk Edit export appends ` + "`#Card Advantage #Graveyard Fill`" + ` automatically so no manual sorting is required in Moxfield.
- **Rich block mix:** Every solid analysis includes:
  - ` + "`metrics`" + ` — Karsten lands vs actual, Avg MV, Bracket, Ramp / Draw / Protection / Removal counts (` + "`status`" + `: ` + "`good|warn|bad|info`" + `).
  - ` + "`callout`" + ` — headline diagnosis and key takeaway (` + "`tone`" + `: ` + "`info|success|warning|danger|tip`" + `).
  - ` + "`qa`" + ` — direct answers with verdict badges (` + "`verdictTone`" + `: ` + "`good|warn|bad|info`" + `) for every question the user asked.
  - ` + "`table`" + ` — optional side-by-side comparison (categories, curve, price tiers, packages).
  - ` + "`card_group`" + ` — interactive action cards (` + "`action`" + `: ` + "`add|cut|swap|keep|explore|trap`" + `, ` + "`priority`" + `: ` + "`must|recommended|optional|situational|avoid`" + `; ` + "`cutCard`" + ` is **required** when ` + "`action == \"swap\"`" + `).
- **Bare mana symbols:** Write ` + "`{2}{W}`" + `, ` + "`{U}`" + `, ` + "`{T}`" + `, ` + "`{U/P}`" + ` **without backticks** and never wrap ` + "`+1/+1`" + ` in braces.
- **Cardmarket EUR pricing (when quoting prices):** Use live ` + "`prices.eur`" + ` and link as ` + "`https://www.cardmarket.com/en/Magic/Cards/<Slug>?sellerCountry=25&language=1`" + `.
- **Language terminology (Polish):** Use ` + "`land / landy / landów / landem`" + ` — never ` + "`ląd / lądy`" + `.
- **Iteration labels:** Write ` + "`iteration.label`" + ` as ` + "`VN — <Short Title>`" + ` (e.g. ` + "`V1 — Initial Audit & Upgrade Plan`" + `).

## 3. Minimal Valid ` + "`analysis.json`" + ` (v1) Skeleton
` + "```json" + `
{
  "version": 1,
  "iteration": {
    "id": "v1",
    "number": 1,
    "label": "V1 — Initial Audit & Upgrade Plan",
    "createdAt": "2027-01-01T12:00:00Z"
  },
  "moxfieldPublicId": "<exact publicId from Moxfield>",
  "moxfieldUrl": "https://moxfield.com/decks/<publicId>",
  "deckName": "<Deck Name>",
  "commander": "<Commander Name>",
  "updatedAt": "2027-01-01T12:00:00Z",
  "goal": {
    "targetBracket": 3,
    "archetype": "Archetype Name",
    "summary": "Concise strategic goal referencing [[Commander Name]].",
    "identity": ["Core pillar 1", "Core pillar 2"],
    "constraints": ["Keep 100 cards", "Stay within target bracket"]
  },
  "sections": [
    {
      "id": "audit",
      "title": "Strategic Audit",
      "icon": "target",
      "defaultOpen": true,
      "blocks": [
        {
          "type": "metrics",
          "items": [
            { "label": "Lands", "value": "35 / 37", "benchmark": "Karsten target", "status": "warn" },
            { "label": "Avg MV", "value": "2.85", "benchmark": "Target <= 3.0", "status": "good" },
            { "label": "Bracket", "value": "B3", "benchmark": "Target B3", "status": "good" }
          ]
        },
        {
          "type": "callout",
          "tone": "warning",
          "title": "Main Bottleneck",
          "body": "Low single-target protection for [[Commander Name]]. Consider [[Boros Charm]] ({R}{W}) or [[Selfless Spirit]] ({1}{W})."
        },
        {
          "type": "qa",
          "items": [
            {
              "question": "Is there enough protection?",
              "verdict": "Too low",
              "verdictTone": "warn",
              "answer": "Only 2 real protection pieces protect your attacker. Add [[Boros Charm]] and [[Celestial Armor]]."
            }
          ]
        }
      ]
    },
    {
      "id": "swaps",
      "title": "Priority Swaps & Additions",
      "icon": "sparkles",
      "defaultOpen": true,
      "blocks": [
        {
          "type": "card_group",
          "id": "priority-swaps",
          "title": "Core Upgrades",
          "items": [
            {
              "id": "swap-1",
              "action": "swap",
              "priority": "must",
              "card": "Boros Charm",
              "cutCard": "Weak Filler Card",
              "targetBoard": "mainboard",
              "reason": "Protects the board from wipes or grants double strike for a lethal swing ({R}{W}).",
              "tags": ["Protection", "Finisher"],
              "pros": ["Flexible modal instant", "Stops board wipes"],
              "cons": ["No exile protection"]
            }
          ]
        }
      ]
    }
  ]
}
` + "```" + `

## 4. Allowed Enums
- ` + "`section.icon`" + `: ` + "`target | chart | shield | zap | sparkles | scale | layers | compass | alert | book`" + `
- ` + "`block.type`" + `: ` + "`markdown | metrics | callout | qa | table | card_group`" + `
- ` + "`item.action`" + `: ` + "`add | cut | swap | keep | explore | trap`" + ` (` + "`cutCard`" + ` required when ` + "`swap`" + `)
- ` + "`item.priority`" + `: ` + "`must | recommended | optional | situational | avoid`" + `
- ` + "`status` / `verdictTone`" + `: ` + "`good | warn | bad | info`" + `
- ` + "`callout.tone`" + `: ` + "`info | success | warning | danger | tip`" + `
- ` + "`targetBoard`" + `: ` + "`mainboard | considering`" + `

After generating ` + "`analysis.json`" + `, call ` + "`optimizer_workspace_save`" + ` (fix any schema errors or quality warnings returned).`

// InspectAnalysisQuality checks a valid analysis.json document for formatting/UX gaps
// (missing interactive card_group blocks, missing metrics, or missing [[Card Name]] hover links).
func InspectAnalysisQuality(rawJSON []byte) []string {
	var doc struct {
		Sections []struct {
			Blocks []struct {
				Type    string `json:"type"`
				Content string `json:"content"`
				Body    string `json:"body"`
				Items   []struct {
					Answer string `json:"answer"`
					Card   string `json:"card"`
				} `json:"items"`
			} `json:"blocks"`
		} `json:"sections"`
	}
	if err := json.Unmarshal(rawJSON, &doc); err != nil {
		return nil
	}

	var (
		cardGroupCount int
		cardItemCount  int
		metricsCount   int
		hasProseText   bool
		hasCardLinks   bool
	)

	for _, sec := range doc.Sections {
		for _, blk := range sec.Blocks {
			switch blk.Type {
			case "card_group":
				cardGroupCount++
				for _, it := range blk.Items {
					if strings.TrimSpace(it.Card) != "" {
						cardItemCount++
					}
				}
			case "metrics":
				if len(blk.Items) > 0 {
					metricsCount++
				}
			case "markdown":
				if strings.TrimSpace(blk.Content) != "" {
					hasProseText = true
					if strings.Contains(blk.Content, "[[") {
						hasCardLinks = true
					}
				}
			case "callout":
				if strings.TrimSpace(blk.Body) != "" {
					hasProseText = true
					if strings.Contains(blk.Body, "[[") {
						hasCardLinks = true
					}
				}
			case "qa":
				for _, qa := range blk.Items {
					if strings.TrimSpace(qa.Answer) != "" {
						hasProseText = true
						if strings.Contains(qa.Answer, "[[") {
							hasCardLinks = true
						}
					}
				}
			}
		}
	}

	var warnings []string
	if cardGroupCount == 0 || cardItemCount == 0 {
		warnings = append(warnings,
			"No interactive `card_group` items found: move recommended adds, cuts, swaps, and traps out of plain Markdown bullets into `card_group` blocks so users get checkboxes, tags, pros/cons, and Scryfall previews.")
	}
	if metricsCount == 0 {
		warnings = append(warnings,
			"No `metrics` block found: include at least one `metrics` block (e.g. Lands vs Karsten target, Avg MV, Bracket, Ramp/Draw/Protection counts).")
	}
	if hasProseText && !hasCardLinks {
		warnings = append(warnings,
			"No `[[Card Name]]` hover links found in prose blocks (`markdown`/`callout`/`qa`): wrap every card mention — especially cards NOT in the deck — in `[[Card Name]]` for Scryfall hover previews.")
	}
	return warnings
}
