package buyable_test

import (
	"context"
	"os"
	"testing"

	"github.com/mbcoward3/grocery-router/internal/buyable"
	"github.com/mbcoward3/grocery-router/internal/ingest"
	"github.com/mbcoward3/grocery-router/internal/ingredientline"
)

// TestCorpusScoreboard grades the whole proposal path (household decisions, then Claude) against
// the household's reviewed recipes, each matched knowing only the other recipes. It calls the
// Claude API, so it runs only when ANTHROPIC_API_KEY is set. The floor is the word-rule matcher
// it replaced (203 of 254, 2026-12-07): Claude must beat it.
func TestCorpusScoreboard(t *testing.T) {
	if os.Getenv("ANTHROPIC_API_KEY") == "" {
		t.Skip("ANTHROPIC_API_KEY is not set")
	}
	documents, err := ingest.ReadDirectory("../../corpus/recipes")
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	sectionIDs := map[string]int64{}
	var items []buyable.Item
	var sections []buyable.Section
	for _, document := range documents {
		for _, section := range document.IngredientSections {
			for _, ingredient := range section.Ingredients {
				item := ingredient.GroceryItem
				if _, ok := sectionIDs[item.StoreSection.Key]; !ok {
					sectionIDs[item.StoreSection.Key] = int64(len(sectionIDs) + 1)
					sections = append(sections, buyable.Section{ID: sectionIDs[item.StoreSection.Key], Name: item.StoreSection.Name})
				}
				if _, ok := ids[item.Key]; !ok {
					ids[item.Key] = int64(len(ids) + 1)
					items = append(items, buyable.Item{ID: ids[item.Key], Name: item.Name, Section: item.StoreSection.Name})
				}
			}
		}
	}
	lineItems := make([]ingredientline.Item, len(items))
	for index, item := range items {
		lineItems[index] = ingredientline.Item{ID: item.ID, Name: item.Name}
	}
	claude := buyable.NewClaude()
	right, wrong, none, total := 0, 0, 0, 0
	for index, document := range documents {
		var mappings []ingredientline.Mapping
		var examples []buyable.Example
		for other, known := range documents {
			if other == index {
				continue
			}
			for _, section := range known.IngredientSections {
				for _, ingredient := range section.Ingredients {
					mappings = append(mappings, ingredientline.Mapping{SourceText: ingredient.SourceText, ItemID: ids[ingredient.GroceryItem.Key]})
					examples = append(examples, buyable.Example{Line: ingredient.SourceText, Item: ingredient.GroceryItem.Name})
				}
			}
		}
		matcher := ingredientline.NewMatcher(lineItems, mappings)
		var lines []string
		var wants []ingest.Ingredient
		for _, section := range document.IngredientSections {
			for _, ingredient := range section.Ingredients {
				lines = append(lines, ingredient.SourceText)
				wants = append(wants, ingredient)
			}
		}
		proposals, err := claude.Propose(context.Background(), buyable.Request{Lines: lines, Items: items, Sections: sections, Examples: examples})
		if err != nil {
			t.Fatalf("%s: %v", document.Key, err)
		}
		for line, want := range wants {
			total++
			got := proposals[line].ItemID
			if item, ok := matcher.Match(want.SourceText); ok {
				got = item.ID
			}
			switch got {
			case ids[want.GroceryItem.Key]:
				right++
			case 0:
				none++
				t.Logf("none   %-60q want %s (new %q)", want.SourceText, want.GroceryItem.Name, proposals[line].NewName)
			default:
				wrong++
				t.Logf("wrong  %-60q want %s", want.SourceText, want.GroceryItem.Name)
			}
		}
	}
	t.Logf("scoreboard: %d of %d right, %d wrong, %d none", right, total, wrong, none)
	if floor := 203; right < floor {
		t.Fatalf("scoreboard %d of %d is below the word rules' %d", right, total, floor)
	}
}
