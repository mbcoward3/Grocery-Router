// Package buyable proposes the grocery item each recipe line is bought as, by asking Claude
// (RECIPE_LIBRARY_SPEC §3.9, D057). The household reduces every line to something it buys at the
// store, named the way it shops ("1 med onion, finely chopped" is Onion; "Flour" is All-Purpose
// Flour). Claude sees the household's items, store sections and the lines it has already mapped,
// and proposes an existing item, a new item, or nothing. A member reviews every proposal before
// anything is saved, and a proposal that names something that does not exist is dropped.
package buyable

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// Item is a household grocery item.
type Item struct {
	ID      int64
	Name    string
	Section string
}

// Section is a household store section.
type Section struct {
	ID   int64
	Name string
}

// Example is a line the household already mapped, and the item it chose.
type Example struct {
	Line string
	Item string
}

// Request is everything Claude sees for one recipe.
type Request struct {
	Lines    []string
	Items    []Item
	Sections []Section
	Examples []Example
}

// Proposal is the item proposed for one line. ItemID names an existing item; otherwise NewName,
// with its section and shopping mode, is a new one; otherwise nothing is proposed.
type Proposal struct {
	ItemID          int64
	NewName         string
	NewSectionID    int64
	NewShoppingMode string
}

// Proposer proposes one item per line, in order.
type Proposer interface {
	Propose(ctx context.Context, request Request) ([]Proposal, error)
}

// Model is the Claude model that proposes items.
const Model = "claude-opus-5-5"

// Claude proposes items with the Claude API.
type Claude struct {
	client anthropic.Client
}

// NewClaude reads its credential the SDK's way (ANTHROPIC_API_KEY).
func NewClaude(options ...option.RequestOption) *Claude {
	options = append([]option.RequestOption{option.WithRequestTimeout(90 * time.Second)}, options...)
	return &Claude{client: anthropic.NewClient(options...)}
}

const instructions = `You map recipe ingredient lines to the grocery item a household buys for them.

The household's grocery list holds only things bought at the store, each named the way the
household shops for it. A line is reduced to that buyable item: amounts, units, preparation and
serving notes are not part of it ("1 med onion, finely chopped" is Onion; "3 garlic cloves" is
Garlic). The household's own earlier mappings show its conventions; follow them over general
knowledge ("Flour" may be All-Purpose Flour, "Mayo" Mayonnaise).

For each line choose one:
- "existing": an item from the household's list is what the household would buy. Prefer this.
- "new": nothing on the list fits. Name the item the way the household's items are named
  (Title Case, generic rather than brand unless the brand is the product), pick its store section
  from the list, and its shopping mode: "counted" for things bought by count or package (eggs,
  onions, cans), "measured" for things bought by amount (flour, milk, ground beef), "presence-only"
  for pantry staples only checked for (salt, black pepper, cooking spray).
- "none": the line names nothing to buy or is too vague to decide ("Serve as you like").

Words that change what is bought are part of the item and must never be dropped: fresh/dried/
frozen/canned, whole/ground, sweetened/unsweetened, salted/unsalted, raw/cooked,
boneless/bone-in, skin-on/skinless, low-sodium, lean percentages, shredded/sliced when sold that
way. Unsalted butter is not Butter; garlic powder is not Garlic. Choosing between two plausible
items ("buns" could be Hamburger Buns or Sandwich Buns), prefer what the recipe suggests, else the
household's most common choice. Plain unqualified water used for cooking maps to Water if the list
has it.

Answer with one proposal per line, in the order given, each with the line's index.`

type answer struct {
	Proposals []struct {
		Index        int    `json:"index"`
		Choice       string `json:"choice"`
		ItemID       int64  `json:"item_id"`
		NewName      string `json:"new_name"`
		SectionID    int64  `json:"section_id"`
		ShoppingMode string `json:"shopping_mode"`
	} `json:"proposals"`
}

var schema = map[string]any{
	"type":                 "object",
	"additionalProperties": false,
	"required":             []string{"proposals"},
	"properties": map[string]any{
		"proposals": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"index", "choice", "item_id", "new_name", "section_id", "shopping_mode"},
				"properties": map[string]any{
					"index":         map[string]any{"type": "integer", "description": "The line's index."},
					"choice":        map[string]any{"type": "string", "enum": []string{"existing", "new", "none"}},
					"item_id":       map[string]any{"type": "integer", "description": "The existing item's id, else 0."},
					"new_name":      map[string]any{"type": "string", "description": "The new item's name, else empty."},
					"section_id":    map[string]any{"type": "integer", "description": "The new item's store section id, else 0."},
					"shopping_mode": map[string]any{"type": "string", "enum": []string{"", "measured", "counted", "presence-only"}},
				},
			},
		},
	},
}

// Propose asks Claude once for the whole recipe.
func (claude *Claude) Propose(ctx context.Context, request Request) ([]Proposal, error) {
	if len(request.Lines) == 0 {
		return nil, nil
	}
	response, err := claude.client.Beta.Messages.New(ctx, anthropic.BetaMessageNewParams{
		Model:     Model,
		MaxTokens: 16000,
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
		System:    []anthropic.BetaTextBlockParam{{Text: instructions}},
		OutputConfig: anthropic.BetaOutputConfigParam{
			Effort: anthropic.BetaOutputConfigEffortMedium,
			Format: anthropic.BetaJSONOutputFormatParam{Schema: schema},
		},
		Messages: []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(prompt(request)))},
	})
	if err != nil {
		return nil, fmt.Errorf("propose items: %w", err)
	}
	if response.StopReason != anthropic.BetaStopReasonEndTurn {
		return nil, fmt.Errorf("propose items: stopped with %q", response.StopReason)
	}
	var text strings.Builder
	for _, block := range response.Content {
		if block.Type == "text" {
			text.WriteString(block.Text)
		}
	}
	var parsed answer
	if err := json.Unmarshal([]byte(text.String()), &parsed); err != nil {
		return nil, fmt.Errorf("propose items: decode answer: %w", err)
	}
	return checked(request, parsed), nil
}

// prompt lists the household's vocabulary and the recipe's lines.
func prompt(request Request) string {
	var builder strings.Builder
	builder.WriteString("<store_sections>\n")
	for _, section := range request.Sections {
		fmt.Fprintf(&builder, "%d\t%s\n", section.ID, section.Name)
	}
	builder.WriteString("</store_sections>\n\n<grocery_items>\n")
	for _, item := range request.Items {
		fmt.Fprintf(&builder, "%d\t%s\t%s\n", item.ID, item.Name, item.Section)
	}
	builder.WriteString("</grocery_items>\n\n<earlier_mappings>\n")
	for _, example := range request.Examples {
		fmt.Fprintf(&builder, "%s\t=> %s\n", example.Line, example.Item)
	}
	builder.WriteString("</earlier_mappings>\n\n<recipe_lines>\n")
	for index, line := range request.Lines {
		fmt.Fprintf(&builder, "%d\t%s\n", index, line)
	}
	builder.WriteString("</recipe_lines>")
	return builder.String()
}

// checked keeps only proposals that name real items and sections, one per line. A new item named
// like an existing one becomes that item.
func checked(request Request, parsed answer) []Proposal {
	items := make(map[int64]bool, len(request.Items))
	byName := make(map[string]int64, len(request.Items))
	for _, item := range request.Items {
		items[item.ID] = true
		byName[strings.ToLower(strings.TrimSpace(item.Name))] = item.ID
	}
	sections := make(map[int64]bool, len(request.Sections))
	for _, section := range request.Sections {
		sections[section.ID] = true
	}
	proposals := make([]Proposal, len(request.Lines))
	for _, entry := range parsed.Proposals {
		if entry.Index < 0 || entry.Index >= len(proposals) {
			continue
		}
		switch entry.Choice {
		case "existing":
			if items[entry.ItemID] {
				proposals[entry.Index] = Proposal{ItemID: entry.ItemID}
			}
		case "new":
			name := strings.TrimSpace(entry.NewName)
			if id, ok := byName[strings.ToLower(name)]; ok {
				proposals[entry.Index] = Proposal{ItemID: id}
				continue
			}
			mode := entry.ShoppingMode
			if mode != "measured" && mode != "counted" && mode != "presence-only" {
				mode = "measured"
			}
			if name != "" && sections[entry.SectionID] {
				proposals[entry.Index] = Proposal{NewName: name, NewSectionID: entry.SectionID, NewShoppingMode: mode}
			}
		}
	}
	return proposals
}
