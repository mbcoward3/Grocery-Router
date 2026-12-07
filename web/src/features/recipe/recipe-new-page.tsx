import { useMutation } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { useEffect, useId, useRef, useState, type FormEvent } from 'react'
import { importRecipe, type RecipeImportSource } from '../../api/client'
import { bookmarklet, clearHandoff, peekHandoff, shortcutScript, type PageHandoff } from './handoff'
import { draftFromImport, emptyDraft, type RecipeDraft } from './recipe-draft'
import { RecipeEditor } from './recipe-edit-page'

interface Started {
  draft: RecipeDraft
  source: RecipeImportSource | null
}

type ImportFrom = { url: string } | { page: PageHandoff }

/**
 * New recipe (RECIPE_LIBRARY_SPEC §3.9): import from a link, from the page open in the member's
 * browser (Send to Grocery Router), or enter by hand, then edit in the shared Recipe editor.
 * Nothing is stored until Save.
 */
export function RecipeNewPage() {
  const navigate = useNavigate()
  const [started, setStarted] = useState<Started | null>(null)
  const [link, setLink] = useState('')
  const [handoff] = useState(peekHandoff)
  const handedOff = useRef(false)
  const linkId = useId()

  const importing = useMutation({
    mutationFn: (from: ImportFrom) => importRecipe(from),
    onSuccess: (imported) => setStarted({ draft: draftFromImport(imported), source: imported.source }),
  })

  // A recipe sent from another page is imported once, as soon as the page opens.
  useEffect(() => {
    if (!handoff || handedOff.current) return
    handedOff.current = true
    clearHandoff()
    setLink(handoff.url)
    importing.mutate({ page: handoff })
  }, [handoff, importing])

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
    if (link.trim() !== '') importing.mutate({ url: link.trim() })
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

      {handoff && importing.isPending && (
        <p className="recipe-new-hint" role="status">Reading the recipe sent from your browser…</p>
      )}

      <form className="edit-panel" onSubmit={submit} aria-busy={importing.isPending}>
        <h2>From a link</h2>
        <div className="edit-field">
          <label htmlFor={linkId}>Recipe link</label>
          <input id={linkId} type="url" inputMode="url" autoComplete="off" placeholder="https://www.example.com/recipe/…"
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

      <SendFromBrowser />
    </section>
  )
}

/**
 * How to set up Send to Grocery Router, for sites such as Allrecipes that refuse the server's
 * request but show the page to the member's own browser.
 */
function SendFromBrowser() {
  const origin = window.location.origin
  const bookmark = useRef<HTMLAnchorElement>(null)
  const [copied, setCopied] = useState<'bookmarklet' | 'shortcut' | null>(null)

  // React refuses javascript: URLs in href, so the bookmarklet link is set directly.
  useEffect(() => {
    bookmark.current?.setAttribute('href', bookmarklet(origin))
  }, [origin])

  async function copy(which: 'bookmarklet' | 'shortcut') {
    await navigator.clipboard.writeText(which === 'bookmarklet' ? bookmarklet(origin) : shortcutScript(origin))
    setCopied(which)
  }

  return (
    <section className="edit-panel recipe-send" aria-labelledby="recipe-send-heading">
      <h2 id="recipe-send-heading">From your browser</h2>
      <p className="recipe-new-hint">
        Some sites, like Allrecipes, refuse requests from Grocery Router but show the page to you. Set this up once,
        then open a recipe in your browser and send it here.
      </p>
      <div className="recipe-send-steps">
        <h3>Computer</h3>
        <p className="recipe-new-hint">Drag this button to your bookmarks bar. On a recipe page, click the bookmark.</p>
        <div className="recipe-new-actions">
          <a className="button" ref={bookmark} onClick={(event) => event.preventDefault()}>Send to Grocery Router</a>
          <button className="button quiet-button" type="button" onClick={() => void copy('bookmarklet')}>
            {copied === 'bookmarklet' ? 'Copied' : 'Copy bookmarklet'}
          </button>
        </div>
        <h3>iPhone</h3>
        <ol className="recipe-new-hint">
          <li>In the Shortcuts app, make a new shortcut named “Send to Grocery Router”. In its settings, turn on Show in Share Sheet.</li>
          <li>Add the action Run JavaScript on Web Page and replace its script with the copied one.</li>
          <li>Add the action Open URLs, using the JavaScript result.</li>
          <li>On a recipe page in Safari, tap Share, then Send to Grocery Router.</li>
        </ol>
        <div className="recipe-new-actions">
          <button className="button quiet-button" type="button" onClick={() => void copy('shortcut')}>
            {copied === 'shortcut' ? 'Copied' : 'Copy Shortcut script'}
          </button>
        </div>
      </div>
    </section>
  )
}
