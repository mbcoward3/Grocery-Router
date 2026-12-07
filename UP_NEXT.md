# Grocery Router — Up Next

Status: **deferred backlog; none of this is v1 scope**  
Current scope: [`PRODUCT.md`](PRODUCT.md)

This document tracks the interview's “not yets”: useful capabilities deliberately excluded
because they would muddy v1. Items move out only through a newly scoped phase; this is not an
implementation queue and its ordering is not priority.

## 1. Purpose

This section is the holding area for ideas deliberately excluded because they would muddy
v1. An item being listed here does not authorize schema or UI work now. Moving one into
scope requires a new phase with its own acceptance criteria.

## 2. Planning intelligence

- **Agent-generated weeks.** Replace or augment uniform random selection with planning over the
  shared catalog. Direction: suggestions computed without runtime AI (D041), OpenAI through
  `openai-go` for offline work (D042), and marked suggestions that join when kept (D043).
- **Planner constraints.** Guests, serving targets, busy nights, effort limits, desired
  leftovers, proteins, cuisines, and must-include constraints beyond direct manual editing.
- **History-aware selection.** The deterministic part, avoiding recipes from the last few
  plans, is built (D052). Recency weighting, favorites, breadth, and other
  cooking-history signals.
- **Reasons and feedback.** Planner explanations, acceptance signals, outcomes, and quality
  measurement.
- **Day assignment.** Optional mapping of a pool to calendar days when household behavior
  justifies it.
- **Leftovers.** Model extra batches, repeat meals, and the distinction between recipes and
  eating occasions.
- **Recipe discovery.** Search for recipes outside the family corpus and propose additions. The
  shared catalog this depends on is proposed in [`CATALOG_INGEST_SPEC.md`](CATALOG_INGEST_SPEC.md).

## 3. Quantity and shopping intelligence

- **Guest/household scaling.** Scale from source yield only after yields and household
  serving behavior are trustworthy.
- **Household baseline batches.** Store a family-adjusted default distinct from the source
  batch when observed rather than guessed.
- **Substitutions and alternatives.** Represent `butter or oil`, raw/cooked/rotisserie
  options, variants, and user-selected defaults without duplicating recipes. Household
  substitution groups (combining yellow and white onion on one family's list) are proposed in
  [`SUBSTITUTIONS_SPEC.md`](SUBSTITUTIONS_SPEC.md).
- **Item-specific conversions.** Reviewed mappings such as count-to-volume for produce or
  raw-to-cooked yield. v1 keeps incompatible requirements separate.
- **Purchase-unit conversion.** Translate recipe requirements into practical amounts to
  buy without underbuying.
- **Package optimization.** Choose package counts/sizes from total need.
- **Store-specific products.** SKUs, prices, promotions, availability, aisle locations, and
  carts.
- **Pantry and inventory.** Track what is actually owned and subtract it only from observed
  state, not assumptions.
- **Purchase history.** Use prior shopping behavior to improve inventory or package advice.

## 4. Corpus and recipe management

- **Recipe onboarding UI.** Adding from a link or by hand is specified in
  `RECIPE_LIBRARY_SPEC.md` §3.9 (approved). Still deferred: pasted and photographed recipes, and
  proposing items for lines the household has never mapped and no name rule covers ("Soup sauce",
  "Tube of biscuits", "of choice"): a shortlist for the member, then catalog slice 3 choosing from
  it.
- **Source editing.** The recipe editor (#57) changes everything but a recipe's source; edit the
  source relationship, attribution, and link from the application too.
- **Agent-assisted onboarding.** Package true-up rules, fixtures, and context as SDK/ADK
  agents rather than relying on a coding-session agent.
- **Agent context tools.** Controlled database queries, exports, and skills that build model
  context directly from PostgreSQL.
- **Subsequent source refresh.** Deliberately compare an approved recipe with a changed
  website; never automatic silent synchronization.
- **Recipe revision history.** Preserve source snapshots, household corrections, approvals,
  and reversions instead of only current truth.
- **Recipe roles and taxonomy.** Mains, sides, breakfasts, lunches, desserts, cuisines,
  proteins, and tags.
- **Advanced recipe filtering.** Filter the corpus by role, time, ingredient, or future metadata. Basic alphabetical browsing and name search are now part of v1.
- **Robust image ingestion.** Download, store, transform, attribute, and provide fallbacks
  for recipe images.

- **Big publishers in the catalog.** Allrecipes and similar sites refuse automated requests, so
  the honest catalog crawler (CATALOG_INGEST_SPEC §2) cannot include them, and the owner wants
  them (2026-12-07). Routes that keep the crawler honest: a licensed recipe-data API (for example
  Edamam or Spoonacular) as a second catalog source; catalog entries for such sites that hold the
  facts (name, ingredients, yield, times) and link to the publisher for the steps; offering
  recipes households imported themselves to other households as ingredients plus a link, which
  needs a rule on what one household's import may share. Decide at the slice 5 usefulness gate.

## 5. Week and list lifecycle

- **Planning ahead.** Build the next plan while the current one is still in use (D051 keeps one
  current plan at a time).
- **Start from a past plan.** Start a new plan from an earlier plan's meals without reopening it
  (reopening exists, D051), only after grocery recomputation and confirmation behavior are
  deliberately specified. The new plan uses the recipes as they are now, never the past plan's
  snapshots (`RECIPE_LIBRARY_SPEC.md` §3.4).
- **History comparison.** Compare meals or grocery outcomes across retained weeks.
- **Sophisticated edit reconciliation.** Warn and resolve when recipe changes collide with
  grocery quantity overrides, removals, or completed lines.
- **Explicit lock/finalize state.** Reconsider only if real use shows that the natural
  plan-then-shop workflow needs enforcement.
- **Household-managed store sections.** Add and rename sections beyond those the corpus
  creates (#69, deferred by the owner on 2026-11-11). Hiding a section is a separate decision.
- **Within-section item ordering.** Section ordering was promoted by issues #36–#38 (D044);
  custom ordering of individual items stays deferred.
- **List export and sharing.** Web Share/Apple Notes, text export, or copy workflows.
- **Offline shopping.** Installed PWA/service worker or another offline-capable list.
- **Interactive cooking mode.** Step completion, timers, wake-lock behavior, and cooking
  notes.

## 6. Platform and household expansion

- **Formal backup/export/import.** Add CNPG object-store backups, restore drills, and portable exports
  with supported runtime-data tools.
- **Generated database releases.** Package and verify a ready-to-restore PostgreSQL snapshot from the
  approved Markdown corpus through an explicit release process.
- **Single-binary packaging.** Embed frontend assets in Go if distribution needs it.
- **Public registration and household invitations.** The approved Google-only authentication phase
  in [`AUTH_HOUSEHOLDS_SPEC.md`](AUTH_HOUSEHOLDS_SPEC.md) admits only the two configured owners.
  Public signup, invitation delivery and acceptance, recovery, and self-service account management
  require a separate product phase.
- **Additional identity providers.** The active identity model is provider-independent, but Apple,
  native passwordless email, passkeys, MFA, and account-linking UI remain deferred until required.
- **Additional household creation.** The auth model supports multiple household memberships, but
  self-service household creation needs a separate rule for obtaining or onboarding a recipe
  corpus; it must not create unexplained copies of the current family's approved data.
- **Offline synchronization.** Reconcile edits made by multiple devices or while detached
  from the local server.

## 7. Optional polish not blocking v1

- Recipe images beyond easy source images.
- More elaborate fraction typography.
- Advanced animation and transition choreography.
- Additional themes beyond the dark-first direction.
- Section ordering was promoted by issues #36–#38 (D044).

## 8. Rules for deferred work

- Deferred features must not leak controls, empty tables, placeholder navigation, or
  explanatory copy into v1.
- v1 may preserve stable IDs and clean relationships that make later migrations possible,
  but it must not implement speculative generalized frameworks.
- Future work should cite the observed v1 limitation that activates it.
- If a deferred feature changes quantity trust or corpus truth, it requires fixtures and
  migration rules at least as strict as the v1 true-up.

---

## 9. Promotion rule

A deferred item moves into an implementation specification only when an observed limitation
or explicit new product decision justifies it. Promotion must define user value, data
requirements, migration impact, failure behavior, and acceptance tests before code begins.
