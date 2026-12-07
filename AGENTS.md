# Grocery Router agent context

## Authority

Read in this order:

1. `PRODUCT.md` for the product as it is: the current behavior and the rules that must hold
2. `AUTH_HOUSEHOLDS_SPEC.md` for the current approved post-v1 authentication phase
3. `CATALOG_INGEST_SPEC.md` for the approved shared recipe catalog pipeline (slices 1–2
   authorized; later slices follow its §8 gates)
4. `SUBSTITUTIONS_SPEC.md` for household substitution groups (approved direction,
   documentation only; implementation not authorized)
5. `RECIPE_LIBRARY_SPEC.md` for the recipe library: following shared catalog recipes and
   editing household recipes in the app (approved; delivery steps 1, 2 and 2b authorized, steps
   3–4 follow its §4 gates)
6. `UP_NEXT.md`
7. `PRODUCT_DECISIONS.md` for rationale

The completed true-up ledger is archived at `archive/trueup/recipes.csv`; it is evidence, not
an active planning authority. Reviews under `archive/reviews/` are history, not requirements.

`archive/interviews/v1-scope-interview.md` is historical and non-authoritative. Do not load it
as routine context; consult it only to recover nuance not settled by the current documents.

## Current state

The old application and contradictory context were intentionally removed. Do not recover the
Python prototype or prior deployment infrastructure as a base.

The corpus foundation is Go, PostgreSQL, Goose, and sqlc. `archive/trueup/recipes.csv` records the
completed disposition of all 25 PDF recipes. Completed household re-review includes 24 approved
bootstrap recipes under `corpus/recipes/` and explicitly excludes Chicken and Dumplings. The
frontend is React/TypeScript/Vite with TanStack Router and TanStack Query; all five screens
(Week, Groceries, Recipes, History, and Recipe detail) are implemented.
Pantry inference, scaling, and recipe discovery remain out of scope. Runtime AI is limited to
proposing grocery items for imported recipe lines (D057), which a member reviews before saving. Authentication
is still excluded from the original v1 contract, but direct Google OIDC and the shared `Coward`
household are now authorized as the focused post-v1 phase in `AUTH_HOUSEHOLDS_SPEC.md`. Public
signup, invitations, additional identity providers, and additional-household creation remain
deferred.

## Corpus rules

- `sources/Recipes.pdf` controls initial corpus membership.
- Linked websites control linked recipe content at true-up time.
- `archive/trueup-evidence/inputs/` is archived supporting evidence only.
- A source may be incomplete; a selectable recipe may not be.
- Every recipe is reviewed individually before verification. Once in-app editing exists, a
  household member's save is that review (`RECIPE_LIBRARY_SPEC.md` §3.3).
- Approved recipes remain as strict Markdown bootstrap files and are ingested one-way.
- PostgreSQL is runtime truth; application code never reads or synchronizes recipe Markdown.
- Ingredient-to-grocery mapping happens during ingestion, never week generation.
- No ingredient contribution may be silently dropped.

## Commands

```sh
go test ./...
go tool sqlc generate
task sql-lint
go run ./cmd/grocery-router trueup-inventory
go run ./cmd/grocery-router corpus-render
go run ./cmd/grocery-router corpus-audit
go run ./cmd/grocery-router corpus-ingest
go run ./cmd/grocery-router migrate
go run ./cmd/grocery-router household-timezone <zone>
task dev
```

`internal/database/migrations/` is the schema authority. Generated files in `internal/store/`
must match `internal/store/queries/` and `sqlc.yaml`. Open PostgreSQL connections through
`internal/database.Open`.

## Working rule

When a desirable capability is outside the documents in the Authority list, record or refine it
in `UP_NEXT.md`; do not add speculative schema, controls, dependencies, or placeholder
architecture to v1.
