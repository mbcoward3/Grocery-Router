import { afterEach, describe, expect, it } from 'vitest'
import { bookmarklet, decodeHandoff, shortcutScript } from './handoff'

afterEach(() => {
  document.head.innerHTML = ''
})

function runShortcut(): string {
  let result = ''
  new Function('completion', shortcutScript('https://groceries.example.com'))((value: string) => { result = value })
  return result
}

describe('browser handoff', () => {
  it('round-trips the page’s recipe data, without reviews, through the address', () => {
    document.head.innerHTML = `
      <link rel="canonical" href="https://www.allrecipes.com/recipe/277194/turkish-eggs-cilbir/">
      <script type="application/ld+json">{"@type":"Recipe","name":"Turkish Eggs (Çılbır)","review":[{"reviewBody":"long"}],"recipeIngredient":["2 eggs"]}</script>
      <script type="application/ld+json">not json</script>`
    const address = runShortcut()
    expect(address.startsWith('https://groceries.example.com/recipes/new#import=')).toBe(true)
    const handoff = decodeHandoff(address.split('#import=')[1] ?? '')
    expect(handoff?.url).toBe('https://www.allrecipes.com/recipe/277194/turkish-eggs-cilbir/')
    expect(handoff?.jsonLd).toHaveLength(2)
    expect(JSON.parse(handoff?.jsonLd[0] ?? '{}')).toEqual({ '@type': 'Recipe', name: 'Turkish Eggs (Çılbır)', recipeIngredient: ['2 eggs'] })
    expect(handoff?.jsonLd[1]).toBe('not json')
  })

  it('returns nothing from a page without recipe data', () => {
    expect(runShortcut()).toBe('')
  })

  it('ignores a malformed handoff', () => {
    expect(decodeHandoff('!!!')).toBeNull()
    expect(decodeHandoff(btoa(JSON.stringify({ url: 1 })))).toBeNull()
  })

  it('is a javascript: bookmark for the app’s origin', () => {
    expect(bookmarklet('https://groceries.example.com')).toMatch(/^javascript:\(\(\)=>\{.*"https:\/\/groceries\.example\.com"\+'\/recipes\/new#import='/)
  })
})
