-- name: CreateDraftRecipe :one
INSERT INTO recipes (
    household_id, key, name, image_url, yield_text,
    hands_on_min_minutes, hands_on_max_minutes,
    unattended_min_minutes, unattended_max_minutes
) VALUES (sqlc.arg(household_id), $1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: GetRecipe :one
SELECT * FROM recipes WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id);

-- name: GetVerifiedRecipe :one
SELECT * FROM recipes WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id) AND status = 'verified';

-- name: GetRecipeByKey :one
SELECT * FROM recipes WHERE household_id = sqlc.arg(household_id) AND key = sqlc.arg(key);

-- name: ListVerifiedRecipes :many
SELECT * FROM recipes WHERE household_id = $1 AND status = 'verified' ORDER BY name;

-- name: MarkRecipeReviewable :one
UPDATE recipes
SET status = 'reviewable', verified_at = NULL,
    updated_at = to_char(clock_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.MS"Z"')
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id) AND status = 'draft'
RETURNING *;

-- name: ReturnRecipeToDraft :one
UPDATE recipes
SET status = 'draft', verified_at = NULL,
    updated_at = to_char(clock_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.MS"Z"')
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id) AND status IN ('reviewable', 'verified')
RETURNING *;

-- name: VerifyRecipe :one
-- verified_by is the member whose save approved the recipe; the bootstrap import leaves it NULL.
UPDATE recipes
SET status = 'verified', verified_at = $1, verified_by = sqlc.narg(verified_by),
    updated_at = to_char(clock_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.MS"Z"')
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id) AND status = 'reviewable'
RETURNING *;

-- name: CreateRecipeSource :one
INSERT INTO recipe_sources (
    recipe_id, relationship, attribution, url, checked_on, is_primary, position
) VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ListRecipeSources :many
SELECT rs.* FROM recipe_sources rs
JOIN recipes r ON r.id = rs.recipe_id
WHERE r.household_id = sqlc.arg(household_id) AND rs.recipe_id = sqlc.arg(recipe_id)
ORDER BY position;

-- name: CreateStoreSection :one
INSERT INTO store_sections (household_id, key, name) VALUES (sqlc.arg(household_id), $1, $2)
RETURNING *;

-- name: CreateBootstrapStoreSection :one
INSERT INTO store_sections (household_id, key, name, display_position)
VALUES (sqlc.arg(household_id), sqlc.arg(key), sqlc.arg(name), default_section_position(sqlc.arg(key)))
RETURNING *;

-- name: GetStoreSectionByKey :one
SELECT * FROM store_sections WHERE household_id = sqlc.arg(household_id) AND key = sqlc.arg(key);

-- name: ListStoreSections :many
SELECT * FROM store_sections WHERE household_id = $1 ORDER BY display_position, name;

-- name: CreateUnit :one
INSERT INTO units (
    key, name, symbol, dimension, to_base_numerator, to_base_denominator
) VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetUnitByKey :one
SELECT * FROM units WHERE key = $1;

-- name: ListUnits :many
SELECT * FROM units ORDER BY dimension, name;

-- name: CreateGroceryItem :one
INSERT INTO grocery_items (household_id, key, name, store_section_id, shopping_mode)
VALUES (sqlc.arg(household_id), $1, $2, $3, $4)
RETURNING *;

-- name: GetGroceryItemByKey :one
SELECT * FROM grocery_items WHERE household_id = sqlc.arg(household_id) AND key = sqlc.arg(key);

-- name: ListGroceryItems :many
-- Each item's section is the household's own placement when it has one (D053), else the
-- reviewed corpus section.
SELECT
    gi.id,
    gi.key,
    gi.name,
    gi.store_section_id AS corpus_section_id,
    ss.id AS store_section_id,
    ss.name AS store_section_name
FROM grocery_items AS gi
LEFT JOIN household_item_sections AS his
    ON his.household_id = gi.household_id AND his.grocery_item_id = gi.id
JOIN store_sections AS ss
    ON ss.household_id = gi.household_id AND ss.id = coalesce(his.store_section_id, gi.store_section_id)
WHERE gi.household_id = $1
ORDER BY gi.name;

-- name: CreateIngredientSection :one
INSERT INTO recipe_ingredient_sections (household_id, recipe_id, name, position)
VALUES (sqlc.arg(household_id), $1, $2, $3)
RETURNING *;

-- name: ListIngredientSections :many
SELECT ris.* FROM recipe_ingredient_sections ris
JOIN recipes r ON r.id = ris.recipe_id
WHERE r.household_id = sqlc.arg(household_id) AND ris.recipe_id = sqlc.arg(recipe_id)
ORDER BY position;

-- name: CreateRecipeIngredient :one
INSERT INTO recipe_ingredients (
    household_id, section_id, grocery_item_id, position, source_text, quantity_kind,
    amount_min_numerator, amount_min_denominator,
    amount_max_numerator, amount_max_denominator,
    unit_id, package_type,
    package_size_numerator, package_size_denominator, package_size_unit_id,
    preparation, is_optional, include_on_grocery_list, display_note
) VALUES (sqlc.arg(household_id), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
RETURNING *;

-- name: ListRecipeIngredients :many
SELECT
    ri.*,
    ris.recipe_id,
    ris.name AS section_name,
    ris.position AS section_position,
    gi.key AS grocery_item_key,
    gi.name AS grocery_item_name,
    gi.shopping_mode,
    ss.name AS store_section_name,
    u.key AS unit_key,
    u.symbol AS unit_symbol,
    psu.key AS package_size_unit_key,
    psu.symbol AS package_size_unit_symbol
FROM recipe_ingredients ri
JOIN recipe_ingredient_sections ris ON ris.id = ri.section_id
LEFT JOIN grocery_items gi ON gi.id = ri.grocery_item_id
LEFT JOIN store_sections ss ON ss.household_id = gi.household_id AND ss.id = gi.store_section_id
LEFT JOIN units u ON u.id = ri.unit_id
LEFT JOIN units psu ON psu.id = ri.package_size_unit_id
WHERE ris.recipe_id = sqlc.arg(recipe_id)
    AND EXISTS (SELECT 1 FROM recipes r WHERE r.id = ris.recipe_id AND r.household_id = sqlc.arg(household_id))
ORDER BY ris.position, ri.position;

-- name: CreateInstructionSection :one
INSERT INTO recipe_instruction_sections (recipe_id, name, position)
VALUES ($1, $2, $3)
RETURNING *;

-- name: ListInstructionSections :many
SELECT ris.* FROM recipe_instruction_sections ris
JOIN recipes r ON r.id = ris.recipe_id
WHERE r.household_id = sqlc.arg(household_id) AND ris.recipe_id = sqlc.arg(recipe_id)
ORDER BY position;

-- name: CreateRecipeStep :one
INSERT INTO recipe_steps (section_id, position, instruction)
VALUES ($1, $2, $3)
RETURNING *;

-- name: ListRecipeSteps :many
SELECT rs.*, ris.recipe_id, ris.name AS section_name, ris.position AS section_position
FROM recipe_steps rs
JOIN recipe_instruction_sections ris ON ris.id = rs.section_id
WHERE ris.recipe_id = sqlc.arg(recipe_id)
    AND EXISTS (SELECT 1 FROM recipes r WHERE r.id = ris.recipe_id AND r.household_id = sqlc.arg(household_id))
ORDER BY ris.position, rs.position;

-- name: CreateReviewFlag :one
INSERT INTO recipe_review_flags (recipe_id, field_path, kind, note)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: ApproveReviewFlag :one
UPDATE recipe_review_flags SET approved = 1
WHERE id = $1
RETURNING *;

-- name: ListRecipeReviewFlags :many
SELECT f.* FROM recipe_review_flags f
JOIN recipes r ON r.id = f.recipe_id
WHERE r.household_id = sqlc.arg(household_id) AND f.recipe_id = sqlc.arg(recipe_id)
ORDER BY field_path, kind;

-- name: CountUnapprovedReviewFlags :one
SELECT count(*) FROM recipe_review_flags f
JOIN recipes r ON r.id = f.recipe_id
WHERE r.household_id = sqlc.arg(household_id) AND f.recipe_id = sqlc.arg(recipe_id) AND approved = 0;

-- name: LockRecipe :one
-- Locks a household recipe for an edit. NO KEY UPDATE still lets plans reference the recipe.
SELECT * FROM recipes
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id)
FOR NO KEY UPDATE;

-- name: UpdateDraftRecipeContent :one
UPDATE recipes
SET name = sqlc.arg(name), image_url = sqlc.narg(image_url), yield_text = sqlc.narg(yield_text),
    hands_on_min_minutes = sqlc.narg(hands_on_min_minutes),
    hands_on_max_minutes = sqlc.narg(hands_on_max_minutes),
    unattended_min_minutes = sqlc.narg(unattended_min_minutes),
    unattended_max_minutes = sqlc.narg(unattended_max_minutes),
    updated_at = to_char(clock_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.MS"Z"')
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id) AND status = 'draft'
RETURNING *;

-- name: DeleteRecipeSources :exec
DELETE FROM recipe_sources WHERE recipe_id = sqlc.arg(recipe_id);

-- name: DeleteRecipeIngredientSections :exec
DELETE FROM recipe_ingredient_sections
WHERE household_id = sqlc.arg(household_id) AND recipe_id = sqlc.arg(recipe_id);

-- name: DeleteRecipeInstructionSections :exec
DELETE FROM recipe_instruction_sections WHERE recipe_id = sqlc.arg(recipe_id);

-- name: DeleteRecipeReviewFlags :exec
DELETE FROM recipe_review_flags WHERE recipe_id = sqlc.arg(recipe_id);

-- name: GetGroceryItemWithSection :one
-- A household grocery item with its reviewed (corpus) store section, as recipe content names it.
SELECT
    gi.id,
    gi.key,
    gi.name,
    gi.shopping_mode,
    ss.id AS store_section_id,
    ss.key AS store_section_key,
    ss.name AS store_section_name
FROM grocery_items AS gi
JOIN store_sections AS ss ON ss.household_id = gi.household_id AND ss.id = gi.store_section_id
WHERE gi.household_id = sqlc.arg(household_id) AND gi.id = sqlc.arg(id);

-- name: GetStoreSection :one
SELECT * FROM store_sections WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id);

-- name: GetUserDisplayName :one
SELECT display_name FROM app_users WHERE id = sqlc.arg(id);

-- name: RecipeNameTaken :one
SELECT EXISTS (
    SELECT 1 FROM recipes
    WHERE household_id = sqlc.arg(household_id) AND name = sqlc.arg(name) AND id <> sqlc.arg(id)
);

-- name: RecipeKeyTaken :one
SELECT EXISTS (
    SELECT 1 FROM recipes WHERE household_id = sqlc.arg(household_id) AND key = sqlc.arg(key)
);

-- name: ListIngredientMappings :many
-- Every recipe line the household has mapped to a grocery item: what import learns from.
SELECT ri.source_text, ri.grocery_item_id::BIGINT AS grocery_item_id
FROM recipe_ingredients AS ri
WHERE ri.household_id = sqlc.arg(household_id) AND ri.grocery_item_id IS NOT NULL;
