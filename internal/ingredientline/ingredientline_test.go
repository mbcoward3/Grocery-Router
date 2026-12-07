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
		{"salt and pepper to taste", ingredientline.Line{Quantity: Q{Kind: "unspecified"}, Name: "salt and pepper", Preparation: "to taste"}},
		{"extra peppers for serving", ingredientline.Line{Quantity: Q{Kind: "unspecified"}, Name: "extra peppers", Preparation: "for serving"}},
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
		{"2 lb boneless, skinless chicken thighs, cubed", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "2", Unit: "lb"}, Name: "boneless skinless chicken thighs", Preparation: "cubed"}},
		{"3 garlic cloves (minced)", ingredientline.Line{Quantity: Q{Kind: "exact", Amount: "3", Unit: "clove"}, Name: "garlic", Note: "minced"}},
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
	for name, want := range map[string]string{"large eggs": "eggs", "boneless skinless chicken breasts": "chicken breasts", "large": "large", "ground beef": "ground beef", "petite diced tomatoes": "petite diced tomatoes", "finely chopped pickles": "pickles", "Onion sliced": "Onion"} {
		if got := ingredientline.ItemName(name); got != want {
			t.Errorf("ItemName(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestMatchItem(t *testing.T) {
	items := []string{"Garlic", "Butter", "Greek Yogurt", "Eggs", "Chicken", "Chicken Breast", "Tomato", "Onion", "Ground Beef", "Fresh Dill",
		"Ground Cumin", "Dried Oregano", "Kosher Salt", "Pickles", "Cheddar Cheese", "Brown Sugar", "Olive Oil", "Sesame Oil"}
	for line, want := range map[string]string{
		"garlic": "Garlic", "unsalted butter": "Butter", "plain whole-milk Greek yogurt": "Greek Yogurt",
		"large eggs": "Eggs", "boneless skinless chicken breasts": "Chicken Breast", "tomatoes": "Tomato",
		"yellow onion": "Onion", "lean ground beef": "Ground Beef", "dill": "Fresh Dill", "whole chicken": "Chicken",
		"garlic powder": "", "chicken broth": "", "beef": "Ground Beef", "garlic butter": "Butter",
		"cumin": "Ground Cumin", "oregano": "Dried Oregano", "salt": "Kosher Salt", "finely chopped pickles": "Pickles",
		"shredded cheddar cheese": "Cheddar Cheese", "sugar": "", "oil": "",
	} {
		got := ""
		if index := ingredientline.MatchItem(line, items); index >= 0 {
			got = items[index]
		}
		if got != want {
			t.Errorf("MatchItem(%q) = %q, want %q", line, got, want)
		}
	}
}
