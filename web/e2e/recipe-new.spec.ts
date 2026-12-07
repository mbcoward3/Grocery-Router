import { expect, test, type Page } from '@playwright/test'

// The mock API imports one page, refuses another, and creates the recipe it is sent.
async function setup(page: Page) {
  const creates: Record<string, unknown>[] = []
  let created: Record<string, unknown> | null = null
  await page.route('**/api/v2/**', async (route) => {
    const request = route.request()
    const path = new URL(request.url()).pathname
    if (path.endsWith('/session')) {
      return route.fulfill({ json: { user: { displayName: 'Cook' }, households: [{ householdID: 'test', householdName: 'Coward', role: 'owner' }] } })
    }
    if (path.endsWith('/recipes/import')) {
      const { url } = request.postDataJSON() as { url: string }
      if (url.includes('blocked')) {
        return route.fulfill({ status: 422, json: { error: { code: 'fetch_refused', message: 'The site refused the request (HTTP 403). Enter the recipe by hand instead.' } } })
      }
      return route.fulfill({ json: {
        name: 'Simple Chili', imageUrl: null, yield: '8 servings',
        handsOn: { minimumMinutes: 15, maximumMinutes: 15 }, unattended: { minimumMinutes: 90, maximumMinutes: 90 },
        ingredients: [{
          sourceText: '1 pound ground beef', quantity: { kind: 'exact', amount: '1', maximum: null, unit: 'lb', package: null },
          preparation: null, optional: false, displayNote: null, itemName: 'ground beef', groceryItemId: null, groceryItem: null, newGroceryItem: null,
        }],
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
  return { creates }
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

  // The amount arrives read from the line, and the item search starts from its name.
  await expect(line.getByRole('textbox', { name: 'Amount', exact: true })).toHaveValue('1')
  await expect(line.getByLabel('Unit')).toHaveValue('lb')
  await expect(line.getByRole('combobox', { name: 'Grocery item' })).toHaveValue('ground beef')
  await page.getByRole('textbox', { name: 'Step 2' }).fill('Simmer for 90 minutes.')
  await line.getByRole('combobox', { name: 'Grocery item' }).focus()
  await line.getByRole('option', { name: /Ground beef/ }).click()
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
