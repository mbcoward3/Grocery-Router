package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/mbcoward3/grocery-router/internal/recipeimport"
)

// RecipeImporter reads one recipe page into an unsaved draft.
type RecipeImporter interface {
	Import(ctx context.Context, url string) (recipeimport.Draft, error)
}

// WithRecipeImporter enables importing recipes from links. Without it, imports fail.
func WithRecipeImporter(importer RecipeImporter) Option {
	return func(server *Server) { server.importer = importer }
}

// recipeImportRequest names a page to fetch (url), or carries the recipe data a member's browser
// read from the page they have open (page). Exactly one is set.
type recipeImportRequest struct {
	URL  *string           `json:"url"`
	Page *recipeImportPage `json:"page"`
}

type recipeImportPage struct {
	URL    string   `json:"url"`
	JSONLD []string `json:"jsonLd"`
}

type recipeImportResponse struct {
	Name                string                     `json:"name"`
	ImageURL            *string                    `json:"imageUrl"`
	Yield               *string                    `json:"yield"`
	HandsOn             durationRange              `json:"handsOn"`
	Unattended          durationRange              `json:"unattended"`
	IngredientLines     []string                   `json:"ingredientLines"`
	InstructionSections []importInstructionSection `json:"instructionSections"`
	Source              importSource               `json:"source"`
}

type importInstructionSection struct {
	Name  string   `json:"name"`
	Steps []string `json:"steps"`
}

type importSource struct {
	Attribution *string `json:"attribution"`
	URL         *string `json:"url"`
}

// importRecipe returns a recipe page as an unsaved draft (RECIPE_LIBRARY_SPEC §3.9): fetched
// from its link, or read from the recipe data the member's browser sent. Nothing is stored.
func (server *Server) importRecipe(response http.ResponseWriter, request *http.Request) {
	if _, ok := server.signedInUser(response, request); !ok {
		return
	}
	var input recipeImportRequest
	if !decodeJSON(response, request, &input) {
		return
	}
	var draft recipeimport.Draft
	var err error
	switch {
	case (input.URL == nil) == (input.Page == nil):
		writeError(response, http.StatusBadRequest, "invalid_request", "Send either url or page.")
		return
	case input.Page != nil:
		draft, err = recipeimport.FromPage(input.Page.URL, input.Page.JSONLD)
	case server.importer == nil:
		writeInternalError(response, request, errors.New("recipe import is not configured"))
		return
	default:
		draft, err = server.importer.Import(request.Context(), *input.URL)
	}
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
		Name:            draft.Name,
		ImageURL:        optionalText(draft.ImageURL),
		Yield:           optionalText(draft.Yield),
		HandsOn:         durationRange{MinimumMinutes: draft.HandsOnMinutes, MaximumMinutes: draft.HandsOnMinutes},
		Unattended:      durationRange{MinimumMinutes: draft.UnattendedMinutes, MaximumMinutes: draft.UnattendedMinutes},
		IngredientLines: append([]string{}, draft.IngredientLines...),
		Source:          importSource{Attribution: optionalText(draft.Attribution), URL: optionalText(draft.URL)},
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
