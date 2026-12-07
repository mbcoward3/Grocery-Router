package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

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
	body.Ingredients = make([]importIngredient, 0, len(draft.IngredientLines))
	for _, text := range draft.IngredientLines {
		ingredient, err := server.importIngredient(request, text)
		if err != nil {
			writeInternalError(response, request, err)
			return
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

// importIngredient parses one line and names the household grocery item whose name it matches
// exactly, ignoring case and a plural s. Anything less certain is left for the member.
func (server *Server) importIngredient(request *http.Request, text string) (importIngredient, error) {
	line := ingredientline.Parse(text)
	ingredient := importIngredient{
		SourceText:  text,
		Quantity:    importQuantity(line.Quantity),
		Preparation: optionalText(line.Preparation),
		Optional:    line.Optional,
		DisplayNote: optionalText(line.Note),
		ItemName:    ingredientline.ItemName(line.Name),
	}
	if ingredient.ItemName == "" {
		return ingredient, nil
	}
	matches, err := server.weeks.ForHousehold(request.PathValue("householdID")).SearchItems(request.Context(), ingredient.ItemName)
	if err != nil {
		return importIngredient{}, err
	}
	for _, match := range matches {
		if match.GroceryItemID != 0 && sameItemName(match.Name, ingredient.ItemName) {
			id, name := match.GroceryItemID, match.Name
			ingredient.GroceryItemID, ingredient.GroceryItem = &id, &name
			break
		}
	}
	return ingredient, nil
}

func sameItemName(a, b string) bool {
	a, b = strings.ToLower(strings.TrimSpace(a)), strings.ToLower(strings.TrimSpace(b))
	if len(a) > len(b) {
		a, b = b, a
	}
	return b == a || b == a+"s" || b == a+"es"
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
