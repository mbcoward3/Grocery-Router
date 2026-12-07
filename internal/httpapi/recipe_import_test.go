package httpapi_test

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mbcoward3/grocery-router/internal/buyable"
	"github.com/mbcoward3/grocery-router/internal/httpapi"
	"github.com/mbcoward3/grocery-router/internal/recipeimport"
	"github.com/mbcoward3/grocery-router/internal/week"
)

type fakeImporter struct {
	draft recipeimport.Draft
	err   error
	urls  []string
}

func (importer *fakeImporter) Import(_ context.Context, url, _ string) (recipeimport.Draft, error) {
	importer.urls = append(importer.urls, url)
	return importer.draft, importer.err
}

// fakeProposer proposes an existing item for a line containing "yogurt", a new item for one
// containing "sumac", and records the lines it was asked about.
type fakeProposer struct {
	yogurt  int64
	section int64
	asked   []string
	err     error
}

func (proposer *fakeProposer) Propose(_ context.Context, request buyable.Request) ([]buyable.Proposal, error) {
	proposer.asked = append(proposer.asked, request.Lines...)
	if proposer.err != nil {
		return nil, proposer.err
	}
	proposals := make([]buyable.Proposal, len(request.Lines))
	for index, line := range request.Lines {
		switch {
		case strings.Contains(line, "yogurt"):
			proposals[index] = buyable.Proposal{ItemID: proposer.yogurt}
		case strings.Contains(line, "sumac"):
			proposals[index] = buyable.Proposal{NewName: "Ground Sumac", NewSectionID: proposer.section, NewShoppingMode: "measured"}
		}
	}
	return proposals, nil
}

func importHandler(t *testing.T, db *sql.DB, userID string, importer httpapi.RecipeImporter, options ...httpapi.Option) http.Handler {
	t.Helper()
	options = append([]httpapi.Option{
		httpapi.WithCurrentUser(func(context.Context) (string, bool) { return userID, userID != "" }),
		httpapi.WithRecipeImporter(importer),
	}, options...)
	return contractHandler(t, httpapi.New(db, week.NewService(db, zeroPicker{}), func() time.Time { return editClock },
		func(_ context.Context, id string) bool { return id == snapshotHousehold }, options...).Handler())
}

func importPath() string { return recipesPath() + "/import" }

func TestImportRecipeReturnsDraftAndStoresNothing(t *testing.T) {
	db := testDB(t)
	fifteen := int64(15)
	importer := &fakeImporter{draft: recipeimport.Draft{
		Name: "Simple Chili", Yield: "8 servings", HandsOnMinutes: &fifteen,
		IngredientLines:     []string{"1 pound ground beef", "2 large eggs, beaten", "1 (15 ounce) can kidney beans", "salt to taste", "2 tablespoons unsalted butter", "2 Tbsp mayo"},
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
	if draft["name"] != "Simple Chili" || draft["imageUrl"] != nil {
		t.Fatalf("draft = %#v", draft)
	}
	ingredients := draft["ingredients"].([]any)
	beef := ingredients[0].(map[string]any)
	if beef["sourceText"] != "1 pound ground beef" || beef["itemName"] != "ground beef" || beef["groceryItemId"] == nil {
		t.Fatalf("beef = %#v", beef)
	}
	if quantity := beef["quantity"].(map[string]any); quantity["kind"] != "exact" || quantity["amount"] != "1" || quantity["unit"] != "lb" {
		t.Fatalf("beef quantity = %#v", quantity)
	}
	eggs := ingredients[1].(map[string]any)
	if eggs["itemName"] != "eggs" || eggs["preparation"] != "beaten" || eggs["groceryItem"] == nil {
		t.Fatalf("eggs = %#v", eggs)
	}
	beans := ingredients[2].(map[string]any)["quantity"].(map[string]any)
	if pkg := beans["package"].(map[string]any); pkg["type"] != "can" || pkg["size"] != "15" || pkg["unit"] != "oz" || beans["unit"] != nil {
		t.Fatalf("beans quantity = %#v", beans)
	}
	if butter := ingredients[4].(map[string]any); butter["groceryItem"] != "Unsalted Butter" {
		t.Fatalf("butter = %#v", butter)
	}
	// Learned from the household's own recipes, which map "Mayo" to Mayonnaise.
	if mayo := ingredients[5].(map[string]any); mayo["groceryItem"] != "Mayonnaise" {
		t.Fatalf("mayo = %#v", mayo)
	}
	if salt := ingredients[3].(map[string]any); salt["quantity"].(map[string]any)["kind"] != "unspecified" {
		t.Fatalf("salt = %#v", salt)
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

func TestImportProposesItemsForLinesTheHouseholdNeverMapped(t *testing.T) {
	db := testDB(t)
	var butter, dairy int64
	if err := db.QueryRow(`SELECT id, store_section_id FROM grocery_items WHERE household_id = $1 AND name = 'Butter'`, snapshotHousehold).Scan(&butter, &dairy); err != nil {
		t.Fatal(err)
	}
	importer := &fakeImporter{draft: recipeimport.Draft{
		Name:            "Turkish Eggs",
		IngredientLines: []string{"2 Tbsp mayo", "1 cup plain Greek yogurt", "1 tsp sumac", "a pinch of something"},
	}}
	proposer := &fakeProposer{yogurt: butter, section: dairy}
	handler := importHandler(t, db, seedUser(t, db, "Pat Example"), importer, httpapi.WithItemProposer(proposer))

	response := request(t, handler, http.MethodPost, importPath(), `{"url":"https://www.example-recipes.com/eggs/"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", response.Code, response.Body.String())
	}
	ingredients := decodeObject(t, response)["ingredients"].([]any)
	line := func(index int) map[string]any { return ingredients[index].(map[string]any) }
	// The household's own earlier mapping answers "mayo"; Claude is not asked about it.
	if line(0)["groceryItem"] != "Mayonnaise" || strings.Join(proposer.asked, "|") != "1 cup plain Greek yogurt|1 tsp sumac|a pinch of something" {
		t.Fatalf("mayo = %#v, asked %v", line(0), proposer.asked)
	}
	if line(1)["groceryItemId"] != float64(butter) || line(1)["newGroceryItem"] != nil {
		t.Fatalf("yogurt = %#v", line(1))
	}
	if item := line(2)["newGroceryItem"].(map[string]any); item["name"] != "Ground Sumac" || item["storeSectionId"] != float64(dairy) || item["shoppingMode"] != "measured" {
		t.Fatalf("sumac = %#v", line(2))
	}
	if line(3)["groceryItemId"] != nil || line(3)["newGroceryItem"] != nil {
		t.Fatalf("pinch = %#v", line(3))
	}
}

func TestImportWithoutProposalsStillReturnsTheDraft(t *testing.T) {
	db := testDB(t)
	importer := &fakeImporter{draft: recipeimport.Draft{Name: "Turkish Eggs", IngredientLines: []string{"1 tsp sumac"}}}
	handler := importHandler(t, db, seedUser(t, db, "Pat Example"), importer, httpapi.WithItemProposer(&fakeProposer{err: errors.New("overloaded")}))
	response := request(t, handler, http.MethodPost, importPath(), `{"url":"https://www.example-recipes.com/eggs/"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", response.Code, response.Body.String())
	}
	if sumac := decodeObject(t, response)["ingredients"].([]any)[0].(map[string]any); sumac["groceryItemId"] != nil || sumac["newGroceryItem"] != nil {
		t.Fatalf("sumac = %#v", sumac)
	}
}
