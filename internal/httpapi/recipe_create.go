package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/mbcoward3/grocery-router/internal/ingest"
	"github.com/mbcoward3/grocery-router/internal/settings"
	"github.com/mbcoward3/grocery-router/internal/store"
)

// recipeCreateRequest is a new household recipe: the edit body plus where it came from.
type recipeCreateRequest struct {
	recipeEditRequest
	Source *recipeCreateSource `json:"source"`
}

// recipeCreateSource names a new recipe's source. A blank attribution means the household.
type recipeCreateSource struct {
	Attribution *string `json:"attribution"`
	URL         *string `json:"url"`
}

// createRecipe adds a household recipe (RECIPE_LIBRARY_SPEC §3.9). It shares the edit's
// validation and write path; the save is the household's approval, so the recipe is verified
// and selectable at once. Invalid content creates nothing and names each rejected field.
func (server *Server) createRecipe(response http.ResponseWriter, request *http.Request) {
	userID, ok := server.signedInUser(response, request)
	if !ok {
		return
	}
	var input recipeCreateRequest
	if !decodeJSON(response, request, &input) {
		return
	}
	edit, problems := recipeEditFromRequest(input.recipeEditRequest)
	if len(problems) > 0 {
		writeInvalidRecipe(response, problems)
		return
	}
	edit.VerifiedBy, edit.Now = userID, server.now()

	householdID := request.PathValue("householdID")
	source, err := server.newRecipeSource(request.Context(), householdID, input.Source)
	if err != nil {
		writeInternalError(response, request, err)
		return
	}
	edit.Content.Source = source

	recipeID, err := server.insertRecipe(request.Context(), householdID, edit)
	var contentErr *ingest.ContentError
	switch {
	case errors.As(err, &contentErr):
		for _, field := range contentErr.Fields {
			problems = append(problems, fieldProblem{Path: requestPath(field.Path), Message: field.Message})
		}
		writeInvalidRecipe(response, problems)
		return
	case err != nil:
		writeInternalError(response, request, err)
		return
	}
	detail, err := server.recipeDetail(request.Context(), householdID, recipeID)
	if err != nil {
		writeInternalError(response, request, err)
		return
	}
	writeJSON(response, http.StatusCreated, detail)
}

// newRecipeSource is the primary source of a new recipe: the given attribution, or the
// household's name, and the link with today's household-local date when there is one.
func (server *Server) newRecipeSource(ctx context.Context, householdID string, input *recipeCreateSource) (ingest.Source, error) {
	source := ingest.Source{Relationship: "source"}
	if input != nil {
		source.Attribution = strings.TrimSpace(text(input.Attribution))
		source.URL = strings.TrimSpace(text(input.URL))
	}
	if source.Attribution == "" {
		name, err := server.queries.GetHouseholdName(ctx, householdID)
		if err != nil {
			return source, err
		}
		source.Attribution = name
	}
	if source.URL != "" {
		zone, err := server.queries.GetHouseholdTimezone(ctx, householdID)
		if err != nil {
			return source, err
		}
		location, err := settings.ValidateTimezone(zone)
		if err != nil {
			location = time.UTC
		}
		source.CheckedOn = server.now().In(location).Format(time.DateOnly)
	}
	return source, nil
}

// insertRecipe creates the recipe in one transaction and returns its ID.
func (server *Server) insertRecipe(ctx context.Context, householdID string, edit ingest.RecipeEdit) (int64, error) {
	tx, err := server.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	recipe, err := ingest.CreateRecipe(ctx, store.New(tx), householdID, edit)
	if err != nil {
		return 0, err
	}
	return recipe.ID, tx.Commit()
}

// signedInUser returns the signed-in member, or writes 401.
func (server *Server) signedInUser(response http.ResponseWriter, request *http.Request) (string, bool) {
	var userID string
	ok := false
	if server.currentUser != nil {
		userID, ok = server.currentUser(request.Context())
	}
	if !ok || userID == "" {
		writeError(response, http.StatusUnauthorized, "authentication_required", "Sign in is required.")
		return "", false
	}
	return userID, true
}
