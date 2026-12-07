# Grocery Router — Recipe library: shared catalog recipes and household edits

Status: **approved by the owner on 2026-11-14** (#55, revision 2). Delivery steps 1 (#56) and 2
(#57) are authorized; steps 3 and 4 are authorized only once the catalog slices they need exist
(§4). **Revision 3, approved by the owner on 2026-12-07,** adds §3.9, adding a household recipe
from a link or by hand, as delivery step 2b, which is authorized. Direction approved by the owner on
2026-11-12: catalog fixes flow to households unless a household edits the recipe, the family's 24
starter recipes stay household recipes, and household edits apply without a second approval.
Reconfirmed by the owner on 2026-11-14: catalog recipes are templates only the pipeline changes,
a household's edits are seen only by that household, past plans never change, and removing a
recipe from a household never removes it from the catalog.
Depends on: [`PRODUCT.md`](PRODUCT.md), [`CATALOG_INGEST_SPEC.md`](CATALOG_INGEST_SPEC.md)

## 1. Problem

Grocery Router is moving to many households sharing one large catalog that suggestion tooling
draws from. Today a household's recipes are loaded once from Markdown files committed to the
repository, cannot be changed afterwards, and past plans read live recipe rows. That pattern does
not scale: a catalog fix would need a copy per household, and every change would need a developer.

## 2. Outcome

- A household's **recipe library** holds two kinds of entries: **catalog recipes it follows**
  (shared, one copy for everyone) and **its own recipes** (household-owned).
- Fixes published to a followed catalog recipe reach every household that follows it.
- A household member can edit any recipe in its library in the app. Editing a followed catalog
  recipe first makes the household its own copy, which no longer receives catalog fixes.
- Past plans never change when a recipe does.
- Committed Markdown is no longer how recipes change.

## 3. Decisions

### 3.1 The library

- Household recipes (the existing `recipes` table, household-owned) and `catalog_recipes`
  (shared, published by the pipeline) stay separate tables.
- Catalog recipes act as templates. No household can edit one; only the catalog pipeline
  publishes changes to it. A household's edits live in its own copy and no other household sees
  them.
- A household's library is its own recipes plus `household_catalog_follows (household_id,
  catalog_key)`. Following a catalog recipe copies nothing.
- What a followed recipe contains is the catalog's **active publication** for that key
  (CATALOG_INGEST_SPEC §6.7). A new publication, correction, withdrawal or rollback reaches
  followers at once. A withdrawn recipe stays in the library as unavailable: it cannot be added to
  a plan, and the household can make it its own from the last version it saw.
- A household recipe made from a catalog recipe records `forked_from_catalog_key` and the version
  it came from. It never changes when the catalog does.
- Selectable recipes for Generate, swap and add are: the household's verified recipes plus its
  available followed catalog recipes. Catalog trust stays release provenance, never `verified`
  (D040), and does not need a household approval to be selectable.

### 3.2 Grocery item identity

- **Catalog grocery items are the shared identity.** Catalog recipes reference them directly.
- Each household grocery item may map to one catalog item (`grocery_items.catalog_item_key`,
  nullable). Two requirements combine on a list only when they resolve to the same catalog item, or
  to the same unmapped household item.
- The family's existing items are mapped once by an operator command that proposes matches by key
  and catalog alias, prints them, and writes only with `--apply`. Unmatched items stay unmapped and
  keep working; they simply never combine with catalog items.
- Household placements (D053) and remembered names (D045) attach to the resolved item, so a
  household's "tortillas are in Bakery" applies to both its own and catalog recipes.

### 3.3 Editing in the app

- A **Recipe edit** screen edits name, image, times, yield, ingredient sections and lines
  (source text, item, quantity, unit, package, preparation, optional), and steps.
- Saving runs the same validation that verification uses today and applies at once in one
  transaction. A member's save is the household's approval: the recipe stays `verified` with a new
  `verified_at` and `verified_by`. An invalid edit is rejected with field errors and nothing changes.
- Editing a followed catalog recipe first creates the household copy (§3.1), replaces the follow
  with it, and points the current plan's occurrences at the copy.
- Choosing an item for a line searches the household's items and the catalog's items. Picking a
  catalog item the household has no row for creates the household item mapped to it.
- Members can also unfollow a catalog recipe and archive their own recipes. Neither deletes
  anything that a plan references; archived and unfollowed recipes stop being selectable.

### 3.4 History

Snapshots, as #56 specifies: each recipe occurrence stores what History shows about its recipe,
and each contribution stores the recipe name, ingredient source text and preparation. History reads
only the snapshots. This applies to both kinds of recipe, because both can now change.

A past plan is never brought up to date. When starting a new plan from a past plan's meals is
built (UP_NEXT §5), it takes the same recipes as they are now, not the past plan's snapshots, and
the past plan stays as it was.

### 3.5 The current plan

When a recipe in the current plan changes (a household edit, or a new catalog publication of a
followed recipe), its list is rebuilt with today's rule (`carryStates`): checked, removed and
plan-only quantities carry over by item, manual rows are untouched, and rows no longer needed go.
A catalog publication rebuilds each affected current plan when it is next read, as aggregation
versions already do, rather than writing to every household at publication time.

### 3.6 Plan occurrences

`week_recipes` references exactly one of `recipe_id` (household) or `catalog_key` (followed),
enforced by a check constraint. Requirements for a plan are read from both sources and aggregated
by the identity in §3.2.

### 3.7 The starter recipes and the Markdown files

- The family's 24 recipes stay household recipes of the `Coward` household, editable like any
  other.
- `corpus/recipes/*.md` stays only as the seed `bootstrap` loads into an **empty** database (fresh
  development and test databases). Nothing syncs it, the running app never reads it, and editing a
  file never changes an existing household. When the catalog can seed a new household, the files
  move to `archive/`.
- There is no `corpus-sync` command.

### 3.8 Not in this phase

Suggestions and the rules for which catalog recipes a household is offered (D043), new-household
signup, merging duplicate household items (aliases in `corpus/item-reviews.yaml`), sharing a
household's own recipe with others, and edit history beyond History snapshots.

### 3.9 Adding a household recipe (revision 3)

A member adds a recipe to the household in the app, either **from a link** or **by hand**. Both
end in the Recipe edit screen, and the member's save is the review, as for an edit (§3.3). This
needs no catalog slice: the new recipe is an ordinary household recipe.

**Entry.** The Recipes screen offers **New recipe**, which asks for a link or offers **Enter by
hand**. Both open the Recipe edit screen in create mode (`/recipes/new`). Nothing is stored until
Save, and Cancel discards the draft. There are no partially saved or server-side drafts.

**One editor.** Create mode is the existing Recipe edit screen, not a second form. The editor
(`RecipeEditor` in `web/src/features/recipe/recipe-edit-page.tsx`) takes a starting draft and a
save action instead of a stored recipe, and both modes use the same sections, line editor, item
picker, step editor, field errors and draft conversion (`recipe-draft.ts`). Only these differ:
where the draft comes from (stored recipe, import, or empty), which endpoint Save calls (`PUT` or
`POST`), where Cancel returns to, and the import's link field and failure message ahead of the
form. The server likewise shares one request body, one validation and one write path between edit
and create.

**From a link.** The member pastes an HTTPS URL.
`POST /api/v2/households/{householdID}/recipes/import` fetches that one page and returns an
unsaved draft:

- The fetch uses `internal/catalog/safefetch` with the page profile: public addresses only (no
  private, loopback or link-local targets, checked on every redirect hop), 5 MiB, 20 seconds. It is
  one member-initiated request, not crawling, so the catalog's site registry, sitemaps, robots
  rules, host pauses and rate limits do not apply. Any public HTTPS site may be imported.
- The request asks as a browser would: the member's own browser name (the User-Agent of their
  import request), a browser's Accept and Accept-Language, and navigation headers. Many recipe
  sites, Allrecipes among them, refuse requests that name an app; self-hosted recipe managers
  (Tandoor, RecipeSage, Mealie) ask as a browser for the same reason (owner, 2026-12-07: a hobby
  project accepts this for one-page imports). The catalog crawler never does this and still
  identifies itself and obeys blocks (CATALOG_INGEST_SPEC §2).
- Extraction uses `internal/catalog/extract` (Schema.org `Recipe` in JSON-LD). When a page has
  several recipe nodes, the first is used.
- The draft carries: name; image URL; hands-on time from `prepTime` and unattended time from
  `cookTime`, blank when absent; yield from `recipeYield` as written; one ingredient section named
  "Ingredients" with one line per `recipeIngredient`, its source text verbatim plus a proposal read
  from that text (below); and the steps from `recipeInstructions` in order, where a `HowToSection`
  becomes a named step section. Markup is stripped and entities decoded.
- Each line is read deterministically (`internal/ingredientline`, owner decision 2026-12-07): a
  leading amount (whole, decimal, fraction, unicode fraction, mixed number, or a range such as
  "2 to 3"), a unit from the unit vocabulary by its common spellings, a package such as
  "1 (15 ounce) can", the preparation after the first comma, "optional", and a second measurement or
  parenthetical ("1 cup/240 ml", "(warm)") as the display note; cases follow Tandoor's parser
  tests. A line with no
  leading amount is unspecified; an amount with no unit counts each. The rest is the item name.
  **Buyable item** (D057). Each line is proposed the household grocery item it is bought as:
  1. *What the household already decided* (`internal/ingredientline` Matcher). Every line already
     mapped in the household's recipes is a rule: a line whose item reads the same once amounts,
     units, preparation, notes, size and cut words, case and plurals are set aside gets the item
     chosen most often for it ("Mayo" is Mayonnaise). A tie proposes nothing. Each saved recipe
     adds its lines; nothing extra is stored.
  2. *Claude* (`internal/buyable`), for the remaining lines, in one request per import. It sees
     the household's items with their sections, its store sections, and every line it has mapped
     with the chosen item, and proposes for each line an existing item, a new item (name, store
     section, shopping mode), or nothing. Its instructions are the household's rules: reduce the
     line to what is bought, follow the household's earlier mappings, and never drop words that
     change what is bought (CATALOG_INGEST_SPEC §5.7). A proposal naming an unknown item or
     section is dropped; a new item named like an existing one is that item.
  3. Otherwise, or when Claude is not configured or fails, no item: the search starts from the
     line's name. Import never fails because of a proposal.
  Nothing is created from a proposal: a proposed new item is created only when the member saves,
  and the member reviews every line first.
  **Scoreboard.** The household's reviewed bootstrap recipes grade proposals, each recipe matched
  knowing only the other recipes. The household-decision layer alone has a floor in the ordinary
  tests (107 of 254 lines); the full path with Claude runs when an API key is set and must beat
  the word-rule matcher it replaced (203 of 254, 2026-12-07).
- Source: relationship `source`, attribution the page's publisher name (else its host), URL the
  page's canonical URL, checked on the household-local date.
- Import writes nothing: no recipe, no evidence, nothing in the `ingest` schema or the catalog.
- When the fetch is refused, fails, or the page has no recipe, import returns a message naming the
  reason (for example "the site refused the request" or "no recipe found on this page") and offers
  **Enter by hand** with the link kept as the source.

**By hand.** The editor opens empty: one ingredient section named "Ingredients" with one empty
line, and one empty step. Source: relationship `source`, attribution the household name, and the
link when one was carried from a failed import.

**Editing the draft.** Everything §3.3 allows: name, image, times, yield, sections, lines and
steps can be changed, added, removed and reordered. An imported line keeps its source text; the
member corrects the proposed amount and picks or creates its grocery item, as the edit screen
already does.
The source is shown but not edited (UP_NEXT "Source editing").

**Save.** `POST /api/v2/households/{householdID}/recipes` takes the same body as the edit
endpoint and uses the same validation and the same write path in one transaction. The recipe is
created verified, with `verified_at` and `verified_by` set to the saving member, and is selectable
at once for Generate, swap and add. Its key is the slug of its name, with `-2`, `-3` and so on
when the household already uses that key; it never changes afterwards. A name the household
already uses is refused as a field error. An invalid save creates nothing and names each rejected
field. On success the app opens the new recipe's detail page.

**Not included.** Pasted text and photographs; creating grocery items from a line's text or mapping it
to the shared catalog (catalog slice 3 interpretation); pages without Schema.org recipe data; and
refreshing an existing recipe from its link (UP_NEXT "Subsequent source refresh").

## 4. Delivery

1. **#56: History snapshots.** As written. Prerequisite for everything below.
2. **In-app recipe editing** for household recipes (§3.3 without the catalog parts), with an API
   endpoint, validation errors, and a current-plan rebuild. #57, rewritten from the withdrawn
   `corpus-sync` plan. Starts after #56 merges. Until catalog items exist, a line picks an existing
   household item or creates a new household item from a name, store section and shopping mode
   (owner, 2026-11-14). Archiving a household recipe is its own small issue after #57.

   - **2b. Adding household recipes** (§3.9): the create and import endpoints, **New recipe** on
     the Recipes screen, and the editor's create mode. Authorized with revision 3 (owner,
     2026-12-07). Needs no catalog slice.

3. **Item mapping** (§3.2): `catalog_item_key`, the proposing command, and aggregation by resolved
   identity. Needs catalog slice 3 items to exist.
4. **Following catalog recipes** (§3.1, §3.6): follows, selectability, occurrences of catalog
   recipes, rebuild on publication, withdrawal handling, and copy-on-edit. Needs catalog slice 4
   publications.

Each step is its own issue and leaves the app working. Issues for steps 3 and 4 are written when
the catalog slice each needs has merged, so they can name real tables and keys.

## 5. Acceptance

- Editing one quantity of a household recipe in the app updates it in place, rebuilds the current
  plan's list with checked state carried, and leaves every past plan's History response unchanged.
- An invalid edit changes nothing and names the field.
- A followed catalog recipe picks up a new publication without any household write, and a past plan
  that used it is unchanged.
- Editing a followed recipe creates exactly one household copy, stops it following catalog fixes,
  and keeps the current plan's list correct.
- A withdrawn catalog recipe cannot be added to a plan, and plans that used it still show it.
- A household-mapped item and the catalog item it maps to combine into one row; an unmapped item
  never silently merges with anything.
- Nothing in the startup path changes an existing household's recipes.
- Importing a page with Schema.org recipe data returns a draft with its name, steps and one line
  per ingredient, and stores nothing.
- A refused or failed import, a page with no recipe, or a link to a private address stores
  nothing and says why.
- Saving a valid draft, imported or entered by hand, creates exactly one verified household recipe
  that Generate, swap and add can use at once. An invalid draft or a name already in use creates
  nothing and names the field.
