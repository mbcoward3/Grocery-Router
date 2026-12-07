import { useMutation } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { useId, useState, type FormEvent } from 'react'
import { importRecipe, type RecipeImportSource } from '../../api/client'
import { draftFromImport, emptyDraft, type RecipeDraft } from './recipe-draft'
import { RecipeEditor } from './recipe-edit-page'

interface Started {
  draft: RecipeDraft
  source: RecipeImportSource | null
}

/**
 * New recipe (RECIPE_LIBRARY_SPEC §3.9): import from a link or enter by hand, then edit in the
 * shared Recipe editor. Nothing is stored until Save.
 */
export function RecipeNewPage() {
  const navigate = useNavigate()
  const [started, setStarted] = useState<Started | null>(null)
  const [link, setLink] = useState('')
  const linkId = useId()

  const importing = useMutation({
    mutationFn: (url: string) => importRecipe(url),
    onSuccess: (imported) => setStarted({ draft: draftFromImport(imported), source: imported.source }),
  })

  if (started) {
    return (
      <RecipeEditor
        initial={started.draft}
        mode={{ kind: 'create', source: started.source, onCancel: () => void navigate({ to: '/recipes' }) }}
      />
    )
  }

  function submit(event: FormEvent) {
    event.preventDefault()
    if (link.trim() !== '') importing.mutate(link.trim())
  }

  // After a failed import, entering by hand keeps the link as the recipe's source.
  function byHand() {
    const url = importing.isError ? link.trim() : ''
    setStarted({ draft: emptyDraft(), source: url ? { attribution: null, url } : null })
  }

  return (
    <section className="recipe-edit" aria-labelledby="recipe-new-heading">
      <Link className="recipe-back" to="/recipes"><span aria-hidden="true">←</span> Recipes</Link>
      <header className="recipe-edit-header">
        <div>
          <div className="eyebrow">New recipe</div>
          <h1 id="recipe-new-heading">Add a recipe</h1>
          <p>Paste a link to a recipe page to fill in the recipe, or enter it by hand. You review everything before it’s saved.</p>
        </div>
      </header>

      <form className="edit-panel" onSubmit={submit} aria-busy={importing.isPending}>
        <h2>From a link</h2>
        <div className="edit-field">
          <label htmlFor={linkId}>Recipe link</label>
          <input id={linkId} type="url" inputMode="url" autoComplete="off" placeholder="https://www.allrecipes.com/recipe/…"
            value={link} onChange={(event) => setLink(event.target.value)} aria-invalid={importing.isError}
            aria-describedby={importing.isError ? `${linkId}-problem` : undefined} />
          {importing.isError && (
            <p className="field-problem" id={`${linkId}-problem`} role="alert">{importing.error.message}</p>
          )}
        </div>
        <div className="recipe-new-actions">
          <button className="button primary" type="submit" disabled={importing.isPending || link.trim() === ''}>
            {importing.isPending ? 'Reading the page…' : 'Import recipe'}
          </button>
        </div>
      </form>

      <section className="edit-panel" aria-labelledby="recipe-by-hand-heading">
        <h2 id="recipe-by-hand-heading">By hand</h2>
        <p className="recipe-new-hint">
          {importing.isError && link.trim() !== ''
            ? 'Start from a blank recipe. The link is kept as its source.'
            : 'Start from a blank recipe.'}
        </p>
        <div className="recipe-new-actions">
          <button className="button" type="button" onClick={byHand}>Enter by hand</button>
        </div>
      </section>
    </section>
  )
}
