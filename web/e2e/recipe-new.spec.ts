import { expect, test, type Page } from '@playwright/test'

// The mock API imports one page, refuses another, and creates the recipe it is sent.
async function setup(page: Page) {
  const creates: Record<string, unknown>[] = []
  const imports: unknown[] = []
  let created: Record<string, unknown> | null = null
  await page.route('**/api/v2/**', async (route) => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (path.endsWith('/session')) {
      return route.fulfill({ json: { user: { displayName: 'Cook' }, households: [{ householdID: 'test', householdName: 'Coward', role: 'owner' }] } })
    }
    if (path.endsWith('/recipes/import')) {
      const body = request.postDataJSON() as { url?: string; page?: { url: string; jsonLd: string[] } }
      imports.push(body)
      if (body.url?.includes('blocked')) {
        return route.fulfill({ status: 422, json: { error: { code: 'fetch_refused', message: 'The site refused the request (HTTP 403). Enter the recipe by hand instead.' } } })
      }
      return route.fulfill({ json: {
        name: 'Simple Chili', imageUrl: null, yield: '8 servings',
        handsOn: { minimumMinutes: 15, maximumMinutes: 15 }, unattended: { minimumMinutes: 90, maximumMinutes: 90 },
        ingredientLines: ['1 pound ground beef'],
        instructionSections: [{ name: 'Method', steps: ['Brown the beef.', 'Simmer for an hour.'] }],
        source: { attribution: 'Example Recipes', url: 'https://www.example.com/chili' },
      } })
    }
    if (path.endsWith('/recipes') && request.method() === 'POST') {
      const body = request.postDataJSON() as Record<string, unknown> & { name: string; ingredientSections: { name: string; ingredients: Record<string, unknown>[] }[] }
      creates.push(body)
      created = {
        id: 30, key: 'simple-chili', name: body.name, imageUrl: null, yield: body.yield, handsOn: body.handsOn, unattended: body.unattended,
        verifiedAt: '2026-12-07T12:00:00.000Z', verifiedBy: 'Cook',
        sources: [{ relationship: 'source', attribution: 'Example Recipes', url: 'https://www.example.com/chili', primary: true }],
        ingredientSections: body.ingredientSections.map((section) => ({
          name: section.name,
          ingredients: section.ingredients.map((line, index) => ({ ...line, id: index + 1, shoppingItem: 'Ground beef' })),
        })),
        instructionSections: (body.instructionSections as { name: string; steps: { instruction: string }[] }[]).map((section) => ({
          name: section.name, steps: section.steps.map((step, index) => ({ id: index + 1, instruction: step.instruction })),
        })),
      }
      return route.fulfill({ status: 201, json: created })
    }
    if (path.endsWith('/recipes/30')) return route.fulfill({ json: created })
    if (path.endsWith('/recipes')) return route.fulfill({ json: { recipes: created ? [created] : [] } })
    if (path.endsWith('/store-sections')) return route.fulfill({ json: { sections: [{ id: 1, name: 'Meat', key: 'meat' }] } })
    if (path.endsWith('/grocery-items')) return route.fulfill({ json: { items: [{ id: 4, name: 'Ground beef', sectionId: 1, section: 'Meat' }] } })
    if (path.endsWith('/week/current')) return route.fulfill({ json: { id: 1, startsOn: '2026-11-08', endsOn: null, recipes: [] } })
    return route.fulfill({ json: {} })
  })
  return { creates, imports }
}

test('importing a link fills the editor, and the edited recipe is saved', async ({ page }) => {
  const { creates } = await setup(page)
  await page.goto('/recipes')
  await page.getByRole('link', { name: 'New recipe' }).click()
  await page.getByLabel('Recipe link').fill('https://www.example.com/chili')
  await page.getByRole('button', { name: 'Import recipe' }).click()

  await expect(page.getByRole('heading', { name: 'Simple Chili' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Example Recipes' })).toBeVisible()
  const line = page.getByRole('group', { name: 'Ingredient 1' })
  await expect(line.getByLabel('As written')).toHaveValue('1 pound ground beef')

  // Edit a step, then pick the line's item and amount.
  await page.getByRole('textbox', { name: 'Step 2' }).fill('Simmer for 90 minutes.')
  await line.getByRole('combobox', { name: 'Grocery item' }).fill('beef')
  await line.getByRole('option', { name: /Ground beef/ }).click()
  await line.getByRole('textbox', { name: 'Amount', exact: true }).fill('1')
  await line.getByLabel('Unit').selectOption('lb')
  await page.getByRole('button', { name: 'Save recipe' }).click()

  await expect(page).toHaveURL(/\/recipes\/30$/)
  expect(creates).toHaveLength(1)
  expect(creates[0]).toMatchObject({
    name: 'Simple Chili',
    source: { attribution: 'Example Recipes', url: 'https://www.example.com/chili' },
    ingredientSections: [{ name: 'Ingredients', ingredients: [{ sourceText: '1 pound ground beef', groceryItemId: 4, quantity: { amount: '1', unit: 'lb' } }] }],
    instructionSections: [{ name: 'Method', steps: [{ instruction: 'Brown the beef.' }, { instruction: 'Simmer for 90 minutes.' }] }],
  })
})

test('a refused link says why and offers entering by hand with the link kept', async ({ page }) => {
  const { creates } = await setup(page)
  await page.goto('/recipes/new')
  await page.getByLabel('Recipe link').fill('https://www.example.com/blocked')
  await page.getByRole('button', { name: 'Import recipe' }).click()
  await expect(page.getByRole('alert')).toContainText('The site refused the request')
  await expect(page.getByText('The link is kept as its source.')).toBeVisible()

  await page.getByRole('button', { name: 'Enter by hand' }).click()
  await expect(page.getByRole('heading', { name: 'Untitled recipe' })).toBeVisible()
  await page.getByLabel('Name', { exact: true }).fill('Grandma Chili')
  const line = page.getByRole('group', { name: 'Ingredient 1' })
  await line.getByLabel('As written').fill('1 lb ground beef')
  await line.getByRole('combobox', { name: 'Grocery item' }).fill('beef')
  await line.getByRole('option', { name: /Ground beef/ }).click()
  await line.getByRole('textbox', { name: 'Amount', exact: true }).fill('1')
  await page.getByRole('textbox', { name: 'Step 1' }).fill('Cook it.')
  await page.getByRole('button', { name: 'Save recipe' }).click()

  await expect(page).toHaveURL(/\/recipes\/30$/)
  expect(creates[0]).toMatchObject({ name: 'Grandma Chili', source: { attribution: null, url: 'https://www.example.com/blocked' } })
})

test('cancel leaves a new recipe unsaved', async ({ page }) => {
  const { creates } = await setup(page)
  await page.goto('/recipes/new')
  await page.getByRole('button', { name: 'Enter by hand' }).click()
  await page.getByRole('button', { name: 'Cancel' }).click()
  await expect(page).toHaveURL(/\/recipes$/)
  expect(creates).toHaveLength(0)
})

test('a recipe sent from the browser opens in the editor', async ({ page }) => {
  const { imports } = await setup(page)
  const handoff = { url: 'https://www.example.com/chili', jsonLd: ['{"@type":"Recipe","name":"Simple Chili"}'] }
  const encoded = Buffer.from(JSON.stringify(handoff)).toString('base64url')
  await page.goto(`/recipes/new#import=${encoded}`)
  await expect(page.getByRole('heading', { name: 'Simple Chili' })).toBeVisible()
  expect(imports).toEqual([{ page: handoff }])
  expect(new URL(page.url()).hash).toBe('')
})

test('the setup offers the bookmarklet for this app', async ({ page }) => {
  await setup(page)
  await page.goto('/recipes/new')
  const bookmark = page.getByRole('link', { name: 'Send to Grocery Router' })
  await expect(bookmark).toHaveAttribute('href', /^javascript:/)
  await expect(bookmark).toHaveAttribute('href', new RegExp(new URL(page.url()).origin.replace(/[.:/]/g, '\\$&')))
})

test('the bookmarklet on a recipe page sends it to the app', async ({ page }) => {
  const { imports } = await setup(page)
  await page.goto('/recipes/new')
  const code = await page.getByRole('link', { name: 'Send to Grocery Router' }).getAttribute('href')
  const reviews = Array.from({ length: 200 }, (_, index) => ({ '@type': 'Review', reviewBody: `Review ${index} `.repeat(40) }))
  await page.route('https://recipes.example.test/**', (route) => route.fulfill({
    contentType: 'text/html',
    body: `<html><head><link rel="canonical" href="https://recipes.example.test/chili">
      <script type="application/ld+json">${JSON.stringify({ '@type': 'Recipe', name: 'Simple Chili', recipeIngredient: ['1 lb beef'], review: reviews })}</script>
      </head><body>Chili</body></html>`,
  }))
  await page.goto('https://recipes.example.test/chili?utm=x')
  await page.evaluate((source) => { new Function(source)() }, (code ?? '').replace(/^javascript:/, ''))
  await expect(page.getByRole('heading', { name: 'Simple Chili' })).toBeVisible()
  const sent = imports[0] as { page: { url: string; jsonLd: string[] } }
  expect(sent.page.url).toBe('https://recipes.example.test/chili')
  expect(JSON.parse(sent.page.jsonLd[0] ?? '{}')).toEqual({ '@type': 'Recipe', name: 'Simple Chili', recipeIngredient: ['1 lb beef'] })
})
