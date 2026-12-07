package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func recipesPath() string {
	return "/api/v2/households/" + snapshotHousehold + "/recipes"
}

func postRecipe(t *testing.T, handler http.Handler, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return request(t, handler, http.MethodPost, recipesPath(), string(encoded))
}

// newRecipeBody copies an existing recipe's content under a new name, as a create request.
func newRecipeBody(t *testing.T, handler http.Handler, recipeID int64, name string, source any) map[string]any {
	t.Helper()
	body := editBody(recipeDetail(t, handler, recipeID))
	body["name"] = name
	body["source"] = source
	return body
}

func firstRecipeID(t *testing.T, handler http.Handler) int64 {
	t.Helper()
	recipes := decodeObject(t, request(t, handler, http.MethodGet, recipesPath(), ""))["recipes"].([]any)
	return int64(recipes[0].(map[string]any)["id"].(float64))
}

func TestCreateRecipeByHandIsVerifiedAndSelectable(t *testing.T) {
	db := testDB(t)
	userID := seedUser(t, db, "Pat Example")
	handler := editHandler(t, db, userID)
	var householdName string
	if err := db.QueryRow(`SELECT name FROM households WHERE id = $1`, snapshotHousehold).Scan(&householdName); err != nil {
		t.Fatal(err)
	}

	created := postRecipe(t, handler, newRecipeBody(t, handler, firstRecipeID(t, handler), "Weeknight Chili", nil))
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body %s", created.Code, created.Body.String())
	}
	detail := decodeObject(t, created)
	if detail["key"] != "weeknight-chili" || detail["verifiedBy"] != "Pat Example" {
		t.Fatalf("created key %v verifiedBy %v, want weeknight-chili by Pat Example", detail["key"], detail["verifiedBy"])
	}
	source := detail["sources"].([]any)[0].(map[string]any)
	if source["attribution"] != householdName || source["url"] != nil || source["relationship"] != "source" {
		t.Fatalf("source = %#v, want the household with no link", source)
	}

	// It can be added to the plan at once.
	currentPlan(t, handler)
	added := request(t, handler, http.MethodPost, "/api/v2/households/"+snapshotHousehold+"/week/current/recipes",
		`{"recipeId":`+jsonNumber(detail["id"])+`}`)
	if added.Code != http.StatusOK {
		t.Fatalf("add to plan status = %d, body %s", added.Code, added.Body.String())
	}
}

func TestCreateRecipeFromLinkRecordsSource(t *testing.T) {
	db := testDB(t)
	handler := editHandler(t, db, seedUser(t, db, "Pat Example"))
	body := newRecipeBody(t, handler, firstRecipeID(t, handler), "Imported Soup",
		map[string]any{"attribution": "Example Kitchen", "url": "https://www.example.com/soup"})
	created := postRecipe(t, handler, body)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body %s", created.Code, created.Body.String())
	}
	source := decodeObject(t, created)["sources"].([]any)[0].(map[string]any)
	if source["attribution"] != "Example Kitchen" || source["url"] != "https://www.example.com/soup" {
		t.Fatalf("source = %#v", source)
	}
	var checkedOn string
	if err := db.QueryRow(`SELECT checked_on FROM recipe_sources s JOIN recipes r ON r.id = s.recipe_id WHERE r.name = 'Imported Soup'`).Scan(&checkedOn); err != nil {
		t.Fatal(err)
	}
	if checkedOn != editClock.Format("2006-01-02") {
		t.Fatalf("checked_on = %q, want %s", checkedOn, editClock.Format("2006-01-02"))
	}
}

func TestCreateRecipeKeyAvoidsExistingKeys(t *testing.T) {
	db := testDB(t)
	handler := editHandler(t, db, seedUser(t, db, "Pat Example"))
	recipeID := firstRecipeID(t, handler)
	first := postRecipe(t, handler, newRecipeBody(t, handler, recipeID, "Lentil Stew", nil))
	second := postRecipe(t, handler, newRecipeBody(t, handler, recipeID, "Lentil Stew!", nil))
	if first.Code != http.StatusCreated || second.Code != http.StatusCreated {
		t.Fatalf("statuses = %d, %d: %s", first.Code, second.Code, second.Body.String())
	}
	if key := decodeObject(t, second)["key"]; key != "lentil-stew-2" {
		t.Fatalf("second key = %v, want lentil-stew-2", key)
	}
}

func TestInvalidRecipeCreateCreatesNothing(t *testing.T) {
	db := testDB(t)
	handler := editHandler(t, db, seedUser(t, db, "Pat Example"))
	recipeID := firstRecipeID(t, handler)
	existing := recipeDetail(t, handler, recipeID)["name"].(string)
	count := func() int {
		var recipes int
		if err := db.QueryRow(`SELECT count(*) FROM recipes`).Scan(&recipes); err != nil {
			t.Fatal(err)
		}
		return recipes
	}
	before := count()

	cases := []struct {
		name   string
		mutate func(body map[string]any)
		path   string
	}{
		{"name in use", func(body map[string]any) { body["name"] = existing }, "name"},
		{"blank name", func(body map[string]any) { body["name"] = " " }, "name"},
		{"no ingredients", func(body map[string]any) { body["ingredientSections"] = []any{} }, "ingredientSections"},
		{"line without item", func(body map[string]any) { delete(line(body, 0, 0), "groceryItemId") }, "ingredientSections[0].ingredients[0].groceryItemId"},
		{"bad link", func(body map[string]any) {
			body["source"] = map[string]any{"attribution": "Somewhere", "url": "not a link"}
		}, "source.url"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := newRecipeBody(t, handler, recipeID, "Brand New Recipe", nil)
			tc.mutate(body)
			response := postRecipe(t, handler, body)
			if response.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, body %s", response.Code, response.Body.String())
			}
			found := false
			for _, field := range decodeObject(t, response)["fields"].([]any) {
				if field.(map[string]any)["path"] == tc.path {
					found = true
				}
			}
			if !found {
				t.Fatalf("no problem at %s in %s", tc.path, response.Body.String())
			}
			if count() != before {
				t.Fatalf("recipe count changed")
			}
		})
	}
}

func TestCreateRecipeRequiresSignedInMember(t *testing.T) {
	db := testDB(t)
	handler := handlerForDB(t, db)
	response := postRecipe(t, handler, newRecipeBody(t, handler, firstRecipeID(t, handler), "Nobody's Recipe", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, body %s", response.Code, response.Body.String())
	}
}

func jsonNumber(value any) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}
