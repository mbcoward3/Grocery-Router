// The browser handoff (RECIPE_LIBRARY_SPEC §3.9): on a recipe page the member has open, the
// "Send to Grocery Router" bookmarklet or iPhone Shortcut reads the page's JSON-LD recipe data
// and opens /recipes/new#import=<data>. The fragment never reaches a server; the app keeps it in
// session storage, so it survives signing in, and posts it to the import endpoint.

export interface PageHandoff {
  url: string
  jsonLd: string[]
}

const fragmentPrefix = '#import='
const storageKey = 'grocery-router:recipe-handoff'

/** Moves a handoff from the address bar into session storage. Call once at startup. */
export function captureHandoff(): void {
  if (!window.location.hash.startsWith(fragmentPrefix)) return
  try {
    window.sessionStorage.setItem(storageKey, window.location.hash.slice(fragmentPrefix.length))
  } catch {
    // Storage can be unavailable (private browsing); the handoff is then lost, not misread.
  }
  window.history.replaceState(window.history.state, '', `${window.location.pathname}${window.location.search}`)
}

/** The waiting handoff, if any, without removing it. */
export function peekHandoff(): PageHandoff | null {
  try {
    const encoded = window.sessionStorage.getItem(storageKey)
    return encoded ? decodeHandoff(encoded) : null
  } catch {
    return null
  }
}

export function clearHandoff(): void {
  try {
    window.sessionStorage.removeItem(storageKey)
  } catch {
    // Nothing to clear.
  }
}

export function decodeHandoff(encoded: string): PageHandoff | null {
  try {
    const base64 = encoded.replace(/-/g, '+').replace(/_/g, '/')
    const binary = atob(base64 + '='.repeat((4 - (base64.length % 4)) % 4))
    const bytes = Uint8Array.from(binary, (character) => character.charCodeAt(0))
    const value: unknown = JSON.parse(new TextDecoder().decode(bytes))
    if (!value || typeof value !== 'object' || !('url' in value) || !('jsonLd' in value)) return null
    const { url, jsonLd } = value
    if (typeof url !== 'string' || !Array.isArray(jsonLd) || !jsonLd.every((block) => typeof block === 'string')) return null
    return { url, jsonLd }
  } catch {
    return null
  }
}

/**
 * The script both the bookmarklet and the Shortcut run on the recipe page. It sends every
 * JSON-LD block (minus reviews and comments, which can be large) and the page's canonical
 * address, then hands the result to finish.
 */
function pageScript(origin: string, finish: string): string {
  return `(()=>{const d=[...document.querySelectorAll('script[type="application/ld+json"]')].map(s=>{try{return JSON.stringify(JSON.parse(s.textContent),(k,v)=>['review','reviews','comment','video'].includes(k)?undefined:v)}catch(e){return s.textContent}});`
    + `if(!d.length){alert('No recipe data was found on this page.');return}`
    + `const c=document.querySelector('link[rel="canonical"]');`
    + `const b=new TextEncoder().encode(JSON.stringify({url:(c&&c.href)||location.href.split('#')[0],jsonLd:d}));let s='';for(const x of b)s+=String.fromCharCode(x);`
    + `const u=${JSON.stringify(origin)}+'/recipes/new#import='+btoa(s).replace(/\\+/g,'-').replace(/\\//g,'_').replace(/=+$/,'');${finish}})()`
}

/** The bookmarklet: opens Grocery Router in the same tab. */
export function bookmarklet(origin: string): string {
  return `javascript:${pageScript(origin, 'location.href=u')}`
}

/** The Shortcut's "Run JavaScript on Web Page" script: returns the address to open. */
export function shortcutScript(origin: string): string {
  return pageScript(origin, 'completion(u)').replace("alert('No recipe data was found on this page.');return", "completion('');return")
}
