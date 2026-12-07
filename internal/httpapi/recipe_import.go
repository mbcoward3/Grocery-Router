package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/mbcoward3/grocery-router/internal/buyable"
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

// WithItemProposer proposes each imported line's grocery item when the household has not mapped
// the same ingredient before. Without it, those lines are left for the member.
func WithItemProposer(proposer buyable.Proposer) Option {
	return func(server *Server) { server.proposer = proposer }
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
	// NewGroceryItem is a proposed item the household does not have yet.
	NewGroceryItem *importNewItem `json:"newGroceryItem"`
}

type importNewItem struct {
	Name           string `json:"name"`
	StoreSectionID int64  `json:"storeSectionId"`
	ShoppingMode   string `json:"shoppingMode"`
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
	ingredients, err := server.importIngredients(request, draft.IngredientLines)
	if err != nil {
		writeInternalError(response, request, err)
		return
	}
	body.Ingredients = ingredients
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

// importIngredients reads each line and proposes the item it is bought as: from what the
// household already decided for the same ingredient, else from Claude when it is configured.
// A failed proposal leaves lines without an item; it never fails the import.
func (server *Server) importIngredients(request *http.Request, lines []string) ([]importIngredient, error) {
	ctx := request.Context()
	householdID := request.PathValue("householdID")
	rows, err := server.queries.ListGroceryItems(ctx, householdID)
	if err != nil {
		return nil, err
	}
	items := make([]ingredientline.Item, len(rows))
	vocabulary := make([]buyable.Item, len(rows))
	names := make(map[int64]string, len(rows))
	for index, row := range rows {
		items[index] = ingredientline.Item{ID: row.ID, Name: row.Name}
		vocabulary[index] = buyable.Item{ID: row.ID, Name: row.Name, Section: row.StoreSectionName}
		names[row.ID] = row.Name
	}
	mapped, err := server.queries.ListIngredientMappings(ctx, householdID)
	if err != nil {
		return nil, err
	}
	mappings := make([]ingredientline.Mapping, len(mapped))
	examples := make([]buyable.Example, 0, len(mapped))
	for index, row := range mapped {
		mappings[index] = ingredientline.Mapping{SourceText: row.SourceText, ItemID: row.GroceryItemID}
		if name, ok := names[row.GroceryItemID]; ok {
			examples = append(examples, buyable.Example{Line: row.SourceText, Item: name})
		}
	}
	matcher := ingredientline.NewMatcher(items, mappings)

	ingredients := make([]importIngredient, len(lines))
	var unknown []int
	for index, text := range lines {
		ingredients[index] = importIngredientLine(text)
		if item, ok := matcher.Match(text); ok {
			ingredients[index].useItem(item.ID, item.Name)
		} else {
			unknown = append(unknown, index)
		}
	}
	if len(unknown) == 0 || server.proposer == nil {
		return ingredients, nil
	}
	sectionRows, err := server.queries.ListStoreSections(ctx, householdID)
	if err != nil {
		return nil, err
	}
	sections := make([]buyable.Section, len(sectionRows))
	for index, row := range sectionRows {
		sections[index] = buyable.Section{ID: row.ID, Name: row.Name}
	}
	unknownLines := make([]string, len(unknown))
	for position, index := range unknown {
		unknownLines[position] = lines[index]
	}
	proposals, err := server.proposer.Propose(ctx, buyable.Request{Lines: unknownLines, Items: vocabulary, Sections: sections, Examples: examples})
	if err != nil {
		slog.WarnContext(ctx, "item proposals failed; lines left for the member", "error", err)
		return ingredients, nil
	}
	for position, index := range unknown {
		proposal := proposals[position]
		switch {
		case proposal.ItemID != 0:
			ingredients[index].useItem(proposal.ItemID, names[proposal.ItemID])
		case proposal.NewName != "":
			ingredients[index].NewGroceryItem = &importNewItem{
				Name: proposal.NewName, StoreSectionID: proposal.NewSectionID, ShoppingMode: proposal.NewShoppingMode,
			}
		}
	}
	return ingredients, nil
}

func (ingredient *importIngredient) useItem(id int64, name string) {
	ingredient.GroceryItemID, ingredient.GroceryItem = &id, &name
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
