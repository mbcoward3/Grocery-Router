import type { components } from './schema'

export type ApiError = components['schemas']['APIError']
export type RecipeSummary = components['schemas']['RecipeSummary']
export type Week = components['schemas']['Week']
export type RecipeDetail = components['schemas']['RecipeDetail']
export type Groceries = components['schemas']['Groceries']
export type GroceryContribution = components['schemas']['GroceryContribution']
export type GroceryLine = components['schemas']['GroceryLine']
export type WeekHistorySummary = components['schemas']['WeekHistorySummary']
export type HistoricalWeek = components['schemas']['HistoricalWeek']
export type Session = components['schemas']['Session']

let householdId: string | null = null

export function setHouseholdId(value: string): void {
  householdId = value
}

function householdPath(path: string): string {
  if (!householdId) throw new Error('No authenticated household is selected.')
  return `/households/${encodeURIComponent(householdId)}${path}`
}

export type FieldProblem = components['schemas']['InvalidRecipe']['fields'][number]

export class ApiRequestError extends Error {
  readonly status: number
  readonly code: string
  /** Each rejected field of a 422 response that names fields, by request path. */
  readonly fields: FieldProblem[]

  constructor(status: number, error: ApiError['error'], fields: FieldProblem[] = []) {
    super(error.message)
    this.name = 'ApiRequestError'
    this.status = status
    this.code = error.code
    this.fields = fields
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`/api/v2${path}`, {
    ...init,
    headers: {
      Accept: 'application/json',
      ...(init?.body ? { 'Content-Type': 'application/json' } : {}),
      ...init?.headers,
    },
  })

  const body: unknown = response.status === 204 ? null : await response.json()
  if (!response.ok) {
    const fallback: ApiError['error'] = {
      code: 'request_failed',
      message: 'The request could not be completed.',
    }
    const error = isApiError(body) ? body.error : fallback
    throw new ApiRequestError(response.status, error, fieldProblems(body))
  }
  return body as T
}

function fieldProblems(value: unknown): FieldProblem[] {
  if (!value || typeof value !== 'object' || !('fields' in value) || !Array.isArray(value.fields)) return []
  return value.fields.filter((field: unknown): field is FieldProblem => Boolean(
    field && typeof field === 'object' && 'path' in field && typeof field.path === 'string' &&
      'message' in field && typeof field.message === 'string',
  ))
}

function isApiError(value: unknown): value is ApiError {
  if (!value || typeof value !== 'object' || !('error' in value)) return false
  const error = value.error
  return Boolean(
    error &&
      typeof error === 'object' &&
      'code' in error &&
      typeof error.code === 'string' &&
      'message' in error &&
      typeof error.message === 'string',
  )
}

export function getSession(): Promise<Session> { return request('/session') }
export async function logout(): Promise<void> { await request('/auth/logout', { method: 'POST' }) }

export function listRecipes(): Promise<{ recipes: RecipeSummary[] }> {
  return request(householdPath('/recipes'))
}

export function getRecipe(recipeId: number): Promise<RecipeDetail> {
  return request(householdPath(`/recipes/${recipeId}`))
}

export type RecipeEdit = components['schemas']['RecipeEdit']
export type RecipeIngredientEdit = components['schemas']['RecipeIngredientEdit']
export type RecipeQuantity = components['schemas']['RecipeQuantity']
export type ShoppingMode = components['schemas']['NewGroceryItem']['shoppingMode']

// editRecipe saves a recipe's complete new content. A rejected save throws an ApiRequestError
// whose fields name each problem.
export function editRecipe(recipeId: number, edit: RecipeEdit): Promise<RecipeDetail> {
  return request(householdPath(`/recipes/${recipeId}`), { method: 'PUT', body: JSON.stringify(edit) })
}

export type RecipeCreate = components['schemas']['RecipeCreate']
export type RecipeImport = components['schemas']['RecipeImport']
export type RecipeImportSource = components['schemas']['RecipeImportSource']

// createRecipe adds a household recipe. A rejected save throws an ApiRequestError whose fields
// name each problem.
export function createRecipe(recipe: RecipeCreate): Promise<RecipeDetail> {
  return request(householdPath('/recipes'), { method: 'POST', body: JSON.stringify(recipe) })
}

// importRecipe reads a recipe page into an unsaved draft. A failure throws an ApiRequestError
// whose message says why.
export function importRecipe(from: { url: string } | { page: { url: string; jsonLd: string[] } }): Promise<RecipeImport> {
  return request(householdPath('/recipes/import'), { method: 'POST', body: JSON.stringify(from) })
}

export async function getCurrentWeek(): Promise<Week | null> {
  try {
    return await request(householdPath('/week/current'))
  } catch (error) {
    if (error instanceof ApiRequestError && error.code === 'no_current_week') return null
    throw error
  }
}

export function listWeekHistory(): Promise<{ weeks: WeekHistorySummary[] }> {
  return request(householdPath('/weeks/history'))
}

export function getHistoricalWeek(weekId: number): Promise<HistoricalWeek> {
  return request(householdPath(`/weeks/history/${weekId}`))
}

export function generateWeek(recipeCount: number): Promise<Week> {
  return request(householdPath('/week/current/generate'), {
    method: 'POST', body: JSON.stringify({ recipeCount }),
  })
}

// closeCurrentWeek ends the current plan now. It never generates the next one.
export async function closeCurrentWeek(): Promise<void> {
  await request(householdPath('/week/current/close'), { method: 'POST' })
}

// reopenWeek makes a past plan current again; the current plan, if any, moves to History.
export function reopenWeek(weekId: number): Promise<Week> {
  return request(householdPath(`/weeks/history/${weekId}/reopen`), { method: 'POST' })
}

export function addRecipe(recipeId: number): Promise<Week> {
  return request(householdPath('/week/current/recipes'), {
    method: 'POST', body: JSON.stringify({ recipeId }),
  })
}

export function removeRecipe(occurrenceId: number): Promise<Week> {
  return request(householdPath(`/week/current/recipes/${occurrenceId}`), { method: 'DELETE' })
}

export function swapRecipe(occurrenceId: number, recipeId: number): Promise<Week> {
  return request(householdPath(`/week/current/recipes/${occurrenceId}`), {
    method: 'PUT', body: JSON.stringify({ recipeId }),
  })
}

export function randomSwapRecipe(occurrenceId: number): Promise<Week> {
  return request(householdPath(`/week/current/recipes/${occurrenceId}/random-swap`), { method: 'POST' })
}

export async function getGroceries(): Promise<Groceries | null> {
  try {
    return await request(householdPath('/week/current/groceries'))
  } catch (error) {
    if (error instanceof ApiRequestError && error.code === 'no_current_week') return null
    throw error
  }
}

export function addGroceryLine(input: string | { name: string; groceryItemId?: number; storeSectionId?: number }): Promise<Groceries> {
  return request(householdPath('/week/current/groceries'), { method: 'POST', body: JSON.stringify(typeof input === 'string' ? { name: input } : input) })
}

export function updateGroceryLine(lineId: number, update: { completed: boolean } | { overrideText: string } | { storeSectionId: number } | { removed: false }): Promise<Groceries> {
  return request(householdPath(`/week/current/groceries/${lineId}`), { method: 'PATCH', body: JSON.stringify(update) })
}

export function removeGroceryLine(lineId: number): Promise<Groceries> {
  return request(householdPath(`/week/current/groceries/${lineId}`), { method: 'DELETE' })
}

export function getGroceryContributions(lineId: number): Promise<{ contributions: GroceryContribution[] }> {
  return request(householdPath(`/week/current/groceries/${lineId}/contributions`))
}

export type StoreSection = components['schemas']['StoreSection']
export type GroceryItemMatch = components['schemas']['GroceryItemMatch']
export function getStoreSections(): Promise<{ sections: StoreSection[] }> { return request(householdPath('/store-sections')) }
export function setStoreSections(input: { sectionIds: number[] } | { reset: true }): Promise<{ sections: StoreSection[] }> {
  return request(householdPath('/store-sections'), { method: 'PUT', body: JSON.stringify(input) })
}
export function searchGroceryItems(term: string): Promise<{ items: GroceryItemMatch[] }> {
  return request(householdPath(`/grocery-items?q=${encodeURIComponent(term)}`))
}

export type HouseholdSettings = components['schemas']['HouseholdSettings']
export function getSettings(): Promise<HouseholdSettings> { return request(householdPath('/settings')) }
export function updateSettings(change: Partial<HouseholdSettings>): Promise<HouseholdSettings> {
  return request(householdPath('/settings'), { method: 'PATCH', body: JSON.stringify(change) })
}
