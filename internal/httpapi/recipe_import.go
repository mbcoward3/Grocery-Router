package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/mbcoward3/grocery-router/internal/ingredientline"
	"github.com/mbcoward3/grocery-router/internal/recipeimport"
)

// RecipeImporter reads one recipe page into an unsaved draft.
type RecipeImporter interface {
	Import(ctx context.Context, url, userAgent string) (recipeimport.Draft, error)
}

// WithRecipeImporter enables importing recipes from links. Without it, imports fail.
func WithRecipeImporter(importer RecipeImporter) Option {
	return func(server *Server) { server.importer = importer }
}

type recipeImportRequest struct {
	URL string `json:"url"`
}

type recipeImportResponse struct {
	Name                string                     `json:"name"`
	ImageURL            *string                    `json:"imageUrl"`
	Yield               *string                    `json:"yield"`
	HandsOn             durationRange              `json:"handsOn"`
	Unattended          durationRange              `json:"unattended"`
	Ingredients         []importIngredient         `json:"ingredients"`
	InstructionSections []importInstructionSection `json:"instructionSections"`
	Source              importSource               `json:"source"`
}

// importIngredient is one ingredient line with what the server read from it: a proposal the
// member reviews before saving.
type importIngredient struct {
	SourceText    string         `json:"sourceText"`
	Quantity      recipeQuantity `json:"quantity"`
	Preparation   *string        `json:"preparation"`
	Optional      bool           `json:"optional"`
	DisplayNote   *string        `json:"displayNote"`
	ItemName      string         `json:"itemName"`
	GroceryItemID *int64         `json:"groceryItemId"`
	GroceryItem   *string        `json:"groceryItem"`
}

type importInstructionSection struct {
	Name  string   `json:"name"`
	Steps []string `json:"steps"`
}

type importSource struct {
	Attribution *string `json:"attribution"`
	URL         *string `json:"url"`
}

// importRecipe fetches one recipe page and returns it as an unsaved draft
// (RECIPE_LIBRARY_SPEC §3.9). Nothing is stored.
func (server *Server) importRecipe(response http.ResponseWriter, request *http.Request) {
	if _, ok := server.signedInUser(response, request); !ok {
		return
	}
	var input recipeImportRequest
	if !decodeJSON(response, request, &input) {
		return
	}
	if server.importer == nil {
		writeInternalError(response, request, errors.New("recipe import is not configured"))
		return
	}
	draft, err := server.importer.Import(request.Context(), input.URL, request.UserAgent())
	var importErr *recipeimport.Error
	switch {
	case errors.As(err, &importErr):
		writeError(response, http.StatusUnprocessableEntity, string(importErr.Kind), importErr.Message)
		return
	case err != nil:
		writeInternalError(response, request, err)
		return
	}
	body := recipeImportResponse{
		Name:       draft.Name,
		ImageURL:   optionalText(draft.ImageURL),
		Yield:      optionalText(draft.Yield),
		HandsOn:    durationRange{MinimumMinutes: draft.HandsOnMinutes, MaximumMinutes: draft.HandsOnMinutes},
		Unattended: durationRange{MinimumMinutes: draft.UnattendedMinutes, MaximumMinutes: draft.UnattendedMinutes},
		Source:     importSource{Attribution: optionalText(draft.Attribution), URL: optionalText(draft.URL)},
	}
	matcher, err := server.ingredientMatcher(request)
	if err != nil {
		writeInternalError(response, request, err)
		return
	}
	body.Ingredients = make([]importIngredient, 0, len(draft.IngredientLines))
	for _, text := range draft.IngredientLines {
		ingredient := importIngredientLine(text)
		if item, ok := matcher.Match(text); ok {
			id, name := item.ID, item.Name
			ingredient.GroceryItemID, ingredient.GroceryItem = &id, &name
		}
		body.Ingredients = append(body.Ingredients, ingredient)
	}
	body.InstructionSections = make([]importInstructionSection, 0, len(draft.InstructionSections))
	for _, section := range draft.InstructionSections {
		body.InstructionSections = append(body.InstructionSections, importInstructionSection{Name: section.Name, Steps: section.Steps})
	}
	writeJSON(response, http.StatusOK, body)
}

func optionalText(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// ingredientMatcher learns from every line the household has already mapped to an item.
func (server *Server) ingredientMatcher(request *http.Request) (*ingredientline.Matcher, error) {
	householdID := request.PathValue("householdID")
	rows, err := server.queries.ListGroceryItems(request.Context(), householdID)
	if err != nil {
		return nil, err
	}
	items := make([]ingredientline.Item, len(rows))
	for index, row := range rows {
		items[index] = ingredientline.Item{ID: row.ID, Name: row.Name}
	}
	mapped, err := server.queries.ListIngredientMappings(request.Context(), householdID)
	if err != nil {
		return nil, err
	}
	mappings := make([]ingredientline.Mapping, len(mapped))
	for index, row := range mapped {
		mappings[index] = ingredientline.Mapping{SourceText: row.SourceText, ItemID: row.GroceryItemID}
	}
	return ingredientline.NewMatcher(items, mappings), nil
}

// importIngredientLine reads one line into a proposal the member reviews.
func importIngredientLine(text string) importIngredient {
	line := ingredientline.Parse(text)
	return importIngredient{
		SourceText:  text,
		Quantity:    importQuantity(line.Quantity),
		Preparation: optionalText(line.Preparation),
		Optional:    line.Optional,
		DisplayNote: optionalText(line.Note),
		ItemName:    ingredientline.ItemName(line.Name),
	}
}

func importQuantity(quantity ingredientline.Quantity) recipeQuantity {
	result := recipeQuantity{Kind: quantity.Kind}
	if quantity.Kind == "unspecified" {
		return result
	}
	result.Amount = &quantity.Amount
	if quantity.Kind == "range" {
		result.Maximum = &quantity.Maximum
	}
	if quantity.Package != nil {
		result.Package = &recipePackage{Type: quantity.Package.Type, Size: optionalText(quantity.Package.Size), Unit: optionalText(quantity.Package.Unit)}
	} else {
		result.Unit = &quantity.Unit
	}
	return result
}
