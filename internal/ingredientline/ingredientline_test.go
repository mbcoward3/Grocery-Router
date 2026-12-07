package ingredientline_test

import (
	"reflect"
	"testing"

	"github.com/mbcoward3/grocery-router/internal/ingredientline"
)

func TestParse(t *testing.T) {
	type Q = ingredientline.Quantity
	type P = ingredientline.Package
	cases := []struct {
		text string
		want ingredientline.Line
	}{
		{"4 large eggs", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "4", Unit: "each"}, Name: "large eggs"}},
		{"1 cup plain Greek yogurt", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "1", Unit: "cup"}, Name: "plain Greek yogurt"}},
		{"2 tablespoons butter, softened", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "2", Unit: "tbsp"}, Name: "butter", Preparation: "softened"}},
		{"1 ½ teaspoons salt", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "1 1/2", Unit: "tsp"}, Name: "salt"}},
		{"½ teaspoon Aleppo pepper (optional)", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "1/2", Unit: "tsp"}, Name: "Aleppo pepper", Optional: true}},
		{"1 (15 ounce) can black beans, rinsed and drained", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "1", Package: &P{Type: "can", Size: "15", Unit: "oz"}}, Name: "black beans", Preparation: "rinsed and drained"}},
		{"2 cans diced tomatoes", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "2", Package: &P{Type: "can"}}, Name: "diced tomatoes"}},
		{"2 to 3 cloves garlic, minced", ingredientline.Line{Quantity: Q{Kind: "range", Amount: "2", Maximum: "3", Unit: "clove"}, Name: "garlic", Preparation: "minced"}},
		{"1-2 Tbsp. olive oil", ingredientline.Line{Quantity: Q{Kind: "range", Amount: "1", Maximum: "2", Unit: "tbsp"}, Name: "olive oil"}},
		{"8 fl oz chicken broth", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "8", Unit: "floz"}, Name: "chicken broth"}},
		{"0.5 lb ground beef", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "0.5", Unit: "lb"}, Name: "ground beef"}},
		{"salt and pepper to taste", ingredientline.Line{Quantity: Q{Kind: "unspecified"}, Name: "salt and pepper to taste"}},
		// Lines from Tandoor's parser test table.
		{"400g unsalted butter", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "400", Unit: "g"}, Name: "unsalted butter"}},
		{"3,5 l water", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "3.5", Unit: "l"}, Name: "water"}},
		{"⅔ cup/140 grams granulated sugar", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "2/3", Unit: "cup"}, Name: "granulated sugar", Note: "140 grams"}},
		{"1½ cups (210 grams) self-rising flour", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "1 1/2", Unit: "cup"}, Name: "self-rising flour", Note: "210 grams"}},
		{"1 1/2 cups / 355 ml water", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "1 1/2", Unit: "cup"}, Name: "water", Note: "355 ml"}},
		{"4 tablespoons/58 grams unsalted butter, melted", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "4", Unit: "tbsp"}, Name: "unsalted butter", Preparation: "melted", Note: "58 grams"}},
		{"1 cup/240 ml milk (warm)", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "1", Unit: "cup"}, Name: "milk", Note: "240 ml; warm"}},
		{"unsalted butter , for greasing", ingredientline.Line{Quantity: Q{Kind: "unspecified"}, Name: "unsalted butter", Preparation: "for greasing"}},
		{"- Lemon wedges", ingredientline.Line{Quantity: Q{Kind: "unspecified"}, Name: "Lemon wedges"}},
		{"1 small sprig of fresh rosemary", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "1", Unit: "sprig"}, Name: "fresh rosemary"}},
		{"1 big bunch of fresh mint , (60g)", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "1", Unit: "bunch"}, Name: "fresh mint", Note: "60g"}},
		{"2-3 c Water", ingredientline.Line{Quantity: Q{Kind: "range", Amount: "2", Maximum: "3", Unit: "cup"}, Name: "Water"}},
		{"1 pinch of paprika", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "1", Unit: "each"}, Name: "pinch of paprika"}},
	}
	for _, tc := range cases {
		t.Run(tc.text, func(t *testing.T) {
			if got := ingredientline.Parse(tc.text); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Parse(%q) =\n%#v\nwant\n%#v", tc.text, got, tc.want)
			}
		})
	}
}

func TestItemName(t *testing.T) {
	if got := ingredientline.ItemName("large eggs"); got != "eggs" {
		t.Fatalf("ItemName = %q", got)
	}
	if got := ingredientline.ItemName("large"); got != "large" {
		t.Fatalf("ItemName(large) = %q", got)
	}
}
