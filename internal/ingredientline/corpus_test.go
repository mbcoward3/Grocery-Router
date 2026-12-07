package ingredientline_test

import (
	"testing"

	"github.com/mbcoward3/grocery-router/internal/ingest"
	"github.com/mbcoward3/grocery-router/internal/ingredientline"
)

// TestCorpusScoreboard grades the household-decision layer alone against the household's own reviewed recipes. Each
// recipe's lines are matched knowing only the other recipes' mappings, as an imported recipe
// would be. Raise the floor when the matcher improves; it must never fall.
func TestCorpusScoreboard(t *testing.T) {
	documents, err := ingest.ReadDirectory("../../corpus/recipes")
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	var items []ingredientline.Item
	for _, document := range documents {
		for _, section := range document.IngredientSections {
			for _, ingredient := range section.Ingredients {
				if _, ok := ids[ingredient.GroceryItem.Key]; !ok {
					ids[ingredient.GroceryItem.Key] = int64(len(ids) + 1)
					items = append(items, ingredientline.Item{ID: ids[ingredient.GroceryItem.Key], Name: ingredient.GroceryItem.Name})
				}
			}
		}
	}
	right, total := 0, 0
	for index, document := range documents {
		var mappings []ingredientline.Mapping
		for other, known := range documents {
			if other == index {
				continue
			}
			for _, section := range known.IngredientSections {
				for _, ingredient := range section.Ingredients {
					mappings = append(mappings, ingredientline.Mapping{SourceText: ingredient.SourceText, ItemID: ids[ingredient.GroceryItem.Key]})
				}
			}
		}
		matcher := ingredientline.NewMatcher(items, mappings)
		for _, section := range document.IngredientSections {
			for _, ingredient := range section.Ingredients {
				total++
				got, ok := matcher.Match(ingredient.SourceText)
				switch {
				case ok && got.ID == ids[ingredient.GroceryItem.Key]:
					right++
				case ok:
					t.Logf("wrong  %-60q %s, want %s", ingredient.SourceText, got.Name, ingredient.GroceryItem.Name)
				default:
					t.Logf("none   %-60q want %s", ingredient.SourceText, ingredient.GroceryItem.Name)
				}
			}
		}
	}
	t.Logf("scoreboard: %d of %d lines name the reviewed item", right, total)
	if floor := 107; right < floor {
		t.Fatalf("scoreboard fell to %d of %d, floor %d", right, total, floor)
	}
}
