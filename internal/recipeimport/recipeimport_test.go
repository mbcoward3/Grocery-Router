package recipeimport_test

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/mbcoward3/grocery-router/internal/catalog/fetchtest"
	"github.com/mbcoward3/grocery-router/internal/recipeimport"
)

// allrecipesLike is shaped like a large recipe site's page: an @graph with the recipe among
// other nodes, an image list, a numeric-and-text yield list, HowToSteps, and entity-encoded text.
const allrecipesLike = `<!doctype html><html><head>
<link rel="canonical" href="https://www.example-recipes.com/recipe/123/simple-chili/">
<script type="application/ld+json">[{"@context":"http://schema.org","@type":["Recipe","NewsArticle"],
"name":"Simple Chili","image":{"@type":"ImageObject","url":"https://images.example-recipes.com/chili.jpg"},
"recipeYield":["8","8 servings"],"prepTime":"PT15M","cookTime":"PT1H30M",
"recipeIngredient":["1 pound ground beef","1 (15 ounce) can kidney beans, drained","2 tablespoons chili powder ","  "],
"recipeInstructions":[{"@type":"HowToStep","text":"Brown the beef in a large pot.\n"},
{"@type":"HowToStep","text":"Stir in beans &amp; chili powder; simmer &lt;b&gt;1 hour&lt;/b&gt;."}],
"publisher":{"@type":"Organization","name":"Example Recipes"}}]</script>
</head><body>Simple Chili</body></html>`

func TestFromPageReadsRecipe(t *testing.T) {
	network := fetchtest.New(t, http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = response.Write([]byte(allrecipesLike))
	}), "www.example-recipes.com")
	importer := recipeimport.New(network.Client(t))

	draft, err := importer.Import(context.Background(), "  https://www.example-recipes.com/recipe/123/simple-chili/#recipe ")
	if err != nil {
		t.Fatal(err)
	}
	fifteen, ninety := int64(15), int64(90)
	want := recipeimport.Draft{
		Name: "Simple Chili", ImageURL: "https://images.example-recipes.com/chili.jpg", Yield: "8 servings",
		HandsOnMinutes: &fifteen, UnattendedMinutes: &ninety,
		IngredientLines: []string{"1 pound ground beef", "1 (15 ounce) can kidney beans, drained", "2 tablespoons chili powder"},
		InstructionSections: []recipeimport.Section{{Name: "Method", Steps: []string{
			"Brown the beef in a large pot.", "Stir in beans & chili powder; simmer 1 hour.",
		}}},
		Attribution: "Example Recipes", URL: "https://www.example-recipes.com/recipe/123/simple-chili/",
	}
	if !reflect.DeepEqual(draft, want) {
		t.Fatalf("draft =\n%#v\nwant\n%#v", draft, want)
	}
}

func TestFromNodeReadsSectionsAndStrings(t *testing.T) {
	draft, err := recipeimport.FromNode([]byte(`{"@type":"Recipe","name":"Layered",
		"recipeIngredient":"1 cup flour",
		"recipeInstructions":[
			{"@type":"HowToSection","name":"Dough","itemListElement":[{"@type":"HowToStep","text":"Mix."},{"@type":"HowToStep","name":"Knead."}]},
			"Rest the dough.",
			{"@type":"HowToSection","name":"Filling","itemListElement":[{"@type":"HowToStep","text":"Stir."}]}],
		"publisher":[{"@type":"Organization","name":"A Site"}],
		"prepTime":"P0DT0H20M","cookTime":"not a duration"}`))
	if err != nil {
		t.Fatal(err)
	}
	if draft.IngredientLines[0] != "1 cup flour" || draft.Attribution != "A Site" || *draft.HandsOnMinutes != 20 || draft.UnattendedMinutes != nil {
		t.Fatalf("draft = %#v", draft)
	}
	want := []recipeimport.Section{
		{Name: "Dough", Steps: []string{"Mix.", "Knead."}},
		{Name: "Method", Steps: []string{"Rest the dough."}},
		{Name: "Filling", Steps: []string{"Stir."}},
	}
	if !reflect.DeepEqual(draft.InstructionSections, want) {
		t.Fatalf("sections = %#v", draft.InstructionSections)
	}

	text, err := recipeimport.FromNode([]byte(`{"name":"Plain","recipeInstructions":"<p>One.</p><p>Two.</p>"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := text.InstructionSections[0].Steps; !reflect.DeepEqual(got, []string{"One.", "Two."}) {
		t.Fatalf("steps = %#v", got)
	}
}

func TestImportFailuresSayWhy(t *testing.T) {
	cases := []struct {
		name    string
		url     string
		handler http.HandlerFunc
		setup   func(*fetchtest.Network)
		kind    recipeimport.Kind
	}{
		{"not https", "http://www.example-recipes.com/x", nil, nil, recipeimport.KindInvalidURL},
		{"not a link", "chili recipe", nil, nil, recipeimport.KindInvalidURL},
		{"refused", "https://www.example-recipes.com/x", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		}, nil, recipeimport.KindRefused},
		{"missing", "https://www.example-recipes.com/x", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}, nil, recipeimport.KindFailed},
		{"no recipe", "https://www.example-recipes.com/x", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><body>Just a blog post</body></html>`))
		}, nil, recipeimport.KindNoRecipe},
		{"redirect to another site", "https://www.example-recipes.com/x", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://elsewhere.example.net/x", http.StatusFound)
		}, nil, recipeimport.KindRefused},
		{"private address", "https://www.example-recipes.com/x", func(http.ResponseWriter, *http.Request) {
			t.Error("a private address was contacted")
		}, func(network *fetchtest.Network) { network.Resolver.Set("www.example-recipes.com", "10.0.0.7") }, recipeimport.KindRefused},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler := tc.handler
			if handler == nil {
				handler = func(http.ResponseWriter, *http.Request) { t.Error("an invalid link was fetched") }
			}
			network := fetchtest.New(t, handler, "www.example-recipes.com", "example-recipes.com", "elsewhere.example.net")
			if tc.setup != nil {
				tc.setup(network)
			}
			_, err := recipeimport.New(network.Client(t)).Import(context.Background(), tc.url)
			var importErr *recipeimport.Error
			if !errors.As(err, &importErr) || importErr.Kind != tc.kind || importErr.Message == "" {
				t.Fatalf("error = %v, want kind %s", err, tc.kind)
			}
		})
	}
}

func TestFromPageReadsBrowserBlocks(t *testing.T) {
	blocks := []string{
		`{"@context":"https://schema.org","@type":"BreadcrumbList","itemListElement":[]}`,
		`[{"@type":["Recipe"],"name":"Turkish Eggs (Çılbır)","recipeIngredient":["2 large eggs","1 cup Greek yogurt"],
		  "recipeInstructions":[{"@type":"HowToStep","text":"Poach the eggs."}],"publisher":{"name":"Allrecipes"}}]`,
	}
	draft, err := recipeimport.FromPage("https://www.allrecipes.com/recipe/277194/turkish-eggs-cilbir/", blocks)
	if err != nil {
		t.Fatal(err)
	}
	if draft.Name != "Turkish Eggs (Çılbır)" || len(draft.IngredientLines) != 2 || draft.Attribution != "Allrecipes" ||
		draft.URL != "https://www.allrecipes.com/recipe/277194/turkish-eggs-cilbir/" {
		t.Fatalf("draft = %#v", draft)
	}
}

func TestFromPageRefusesBadInput(t *testing.T) {
	recipe := `{"@type":"Recipe","name":"X","recipeIngredient":["1 egg"]}`
	cases := []struct {
		name   string
		url    string
		blocks []string
		kind   recipeimport.Kind
	}{
		{"not https", "http://example.com/x", []string{recipe}, recipeimport.KindInvalidURL},
		{"no blocks", "https://example.com/x", nil, recipeimport.KindNoRecipe},
		{"no recipe", "https://example.com/x", []string{`{"@type":"WebPage"}`}, recipeimport.KindNoRecipe},
		{"script break-out", "https://example.com/x", []string{recipe + `</script><script>`}, recipeimport.KindNoRecipe},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := recipeimport.FromPage(tc.url, tc.blocks)
			var importErr *recipeimport.Error
			if !errors.As(err, &importErr) || importErr.Kind != tc.kind {
				t.Fatalf("error = %v, want %s", err, tc.kind)
			}
		})
	}
}
