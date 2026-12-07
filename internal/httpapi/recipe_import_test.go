package httpapi_test

import (
	"context"
	"database/sql"
	"net/http"
	"testing"
	"time"

	"github.com/mbcoward3/grocery-router/internal/httpapi"
	"github.com/mbcoward3/grocery-router/internal/recipeimport"
	"github.com/mbcoward3/grocery-router/internal/week"
)

type fakeImporter struct {
	draft recipeimport.Draft
	err   error
	urls  []string
}

func (importer *fakeImporter) Import(_ context.Context, url string) (recipeimport.Draft, error) {
	importer.urls = append(importer.urls, url)
	return importer.draft, importer.err
}

func importHandler(t *testing.T, db *sql.DB, userID string, importer httpapi.RecipeImporter) http.Handler {
	t.Helper()
	return contractHandler(t, httpapi.New(db, week.NewService(db, zeroPicker{}), func() time.Time { return editClock },
		func(_ context.Context, id string) bool { return id == snapshotHousehold },
		httpapi.WithCurrentUser(func(context.Context) (string, bool) { return userID, userID != "" }),
		httpapi.WithRecipeImporter(importer),
	).Handler())
}

func importPath() string { return recipesPath() + "/import" }

func TestImportRecipeReturnsDraftAndStoresNothing(t *testing.T) {
	db := testDB(t)
	fifteen := int64(15)
	importer := &fakeImporter{draft: recipeimport.Draft{
		Name: "Simple Chili", Yield: "8 servings", HandsOnMinutes: &fifteen,
		IngredientLines:     []string{"1 pound ground beef"},
		InstructionSections: []recipeimport.Section{{Name: "Method", Steps: []string{"Brown the beef."}}},
		Attribution:         "Example Recipes", URL: "https://www.example-recipes.com/chili/",
	}}
	handler := importHandler(t, db, seedUser(t, db, "Pat Example"), importer)
	var before int
	if err := db.QueryRow(`SELECT count(*) FROM recipes`).Scan(&before); err != nil {
		t.Fatal(err)
	}

	response := request(t, handler, http.MethodPost, importPath(), `{"url":"https://www.example-recipes.com/chili/"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", response.Code, response.Body.String())
	}
	draft := decodeObject(t, response)
	if draft["name"] != "Simple Chili" || draft["imageUrl"] != nil || draft["ingredientLines"].([]any)[0] != "1 pound ground beef" {
		t.Fatalf("draft = %#v", draft)
	}
	if handsOn := draft["handsOn"].(map[string]any); handsOn["minimumMinutes"] != 15.0 || handsOn["maximumMinutes"] != 15.0 {
		t.Fatalf("handsOn = %#v", handsOn)
	}
	if unattended := draft["unattended"].(map[string]any); unattended["minimumMinutes"] != nil {
		t.Fatalf("unattended = %#v", unattended)
	}
	if source := draft["source"].(map[string]any); source["attribution"] != "Example Recipes" {
		t.Fatalf("source = %#v", source)
	}
	var after int
	if err := db.QueryRow(`SELECT count(*) FROM recipes`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before || len(importer.urls) != 1 {
		t.Fatalf("recipes %d -> %d, imports %v", before, after, importer.urls)
	}
}

func TestImportRecipeFailureSaysWhy(t *testing.T) {
	db := testDB(t)
	importer := &fakeImporter{err: &recipeimport.Error{Kind: recipeimport.KindRefused, Message: "The site refused the request (HTTP 403)."}}
	handler := importHandler(t, db, seedUser(t, db, "Pat Example"), importer)
	response := request(t, handler, http.MethodPost, importPath(), `{"url":"https://www.example-recipes.com/chili/"}`)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body %s", response.Code, response.Body.String())
	}
	failure := decodeObject(t, response)["error"].(map[string]any)
	if failure["code"] != "fetch_refused" || failure["message"] != "The site refused the request (HTTP 403)." {
		t.Fatalf("error = %#v", failure)
	}
}

func TestImportRecipeRequiresSignedInMember(t *testing.T) {
	db := testDB(t)
	importer := &fakeImporter{}
	handler := importHandler(t, db, "", importer)
	response := request(t, handler, http.MethodPost, importPath(), `{"url":"https://www.example-recipes.com/chili/"}`)
	if response.Code != http.StatusUnauthorized || len(importer.urls) != 0 {
		t.Fatalf("status = %d, imports %v", response.Code, importer.urls)
	}
}

func TestImportRecipeFromBrowserPage(t *testing.T) {
	db := testDB(t)
	importer := &fakeImporter{}
	handler := importHandler(t, db, seedUser(t, db, "Pat Example"), importer)
	body := `{"page":{"url":"https://www.allrecipes.com/recipe/277194/turkish-eggs-cilbir/","jsonLd":["{\"@type\":\"Recipe\",\"name\":\"Turkish Eggs\",\"recipeIngredient\":[\"2 eggs\"],\"publisher\":{\"name\":\"Allrecipes\"}}"]}}`
	response := request(t, handler, http.MethodPost, importPath(), body)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", response.Code, response.Body.String())
	}
	draft := decodeObject(t, response)
	if draft["name"] != "Turkish Eggs" || draft["source"].(map[string]any)["attribution"] != "Allrecipes" || len(importer.urls) != 0 {
		t.Fatalf("draft = %#v, fetched %v", draft, importer.urls)
	}

	both := request(t, handler, http.MethodPost, importPath(), `{"url":"https://example.com/x","page":{"url":"https://example.com/x","jsonLd":[]}}`)
	if both.Code != http.StatusBadRequest {
		t.Fatalf("url and page status = %d", both.Code)
	}
}
