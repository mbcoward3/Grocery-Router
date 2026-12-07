import { describe, expect, it } from 'vitest'
import type { RecipeImport } from '../../api/client'
import { draftFromImport, editFromDraft, emptyDraft } from './recipe-draft'

const imported: RecipeImport = {
  name: 'Simple Chili', imageUrl: 'https://images.example.com/chili.jpg', yield: '8 servings',
  handsOn: { minimumMinutes: 15, maximumMinutes: 15 }, unattended: { minimumMinutes: null, maximumMinutes: null },
  ingredients: [
    {
      sourceText: '1 pound ground beef', quantity: { kind: 'exact', amount: '1', maximum: null, unit: 'lb', package: null },
      preparation: null, optional: false, displayNote: null, itemName: 'ground beef', groceryItemId: 7, groceryItem: 'Ground beef', newGroceryItem: null,
    },
    {
      sourceText: '1 (15 ounce) can kidney beans, drained',
      quantity: { kind: 'exact', amount: '1', maximum: null, unit: null, package: { type: 'can', size: '15', unit: 'oz' } },
      preparation: 'drained', optional: false, displayNote: null, itemName: 'kidney beans', groceryItemId: null, groceryItem: null,
      newGroceryItem: { name: 'Kidney Beans', storeSectionId: 3, shoppingMode: 'counted' },
    },
  ],
  instructionSections: [{ name: 'Method', steps: ['Brown the beef.', 'Simmer.'] }],
  source: { attribution: 'Example Recipes', url: 'https://www.example.com/chili' },
}

describe('new recipe drafts', () => {
  it('fills each imported line with what the server read, for the member to review', () => {
    const draft = draftFromImport(imported)
    expect(draft.name).toBe('Simple Chili')
    expect(draft.handsOnMin).toBe('15')
    expect(draft.unattendedMin).toBe('')
    const [beef, beans] = draft.ingredientSections[0]!.lines
    expect(beef!.sourceText).toBe('1 pound ground beef')
    expect(beef!.quantity).toMatchObject({ kind: 'exact', amount: '1', measure: 'lb' })
    expect(beef!.item).toEqual({ kind: 'existing', id: 7, name: 'Ground beef' })
    expect(beans!.quantity).toMatchObject({ amount: '1', measure: 'package', packageType: 'can', packageSize: '15', packageUnit: 'oz' })
    expect(beans!.preparation).toBe('drained')
    expect(beans!.item).toEqual({ kind: 'new', name: 'Kidney Beans', storeSectionId: 3, shoppingMode: 'counted' })
    expect(beans!.itemHint).toBe('kidney beans')
    expect(draft.instructionSections[0]!.steps.map((step) => step.instruction)).toEqual(['Brown the beef.', 'Simmer.'])
  })

  it('starts an import without ingredients or steps from blank rows', () => {
    const draft = draftFromImport({ ...imported, ingredients: [], instructionSections: [] })
    expect(draft.ingredientSections[0]!.lines).toHaveLength(1)
    expect(draft.instructionSections[0]!.steps).toHaveLength(1)
  })

  it('saves a blank draft with the same body as an edit', () => {
    const body = editFromDraft(emptyDraft())
    expect(body.name).toBe('')
    expect(body.ingredientSections[0]?.ingredients[0]?.groceryItemId).toBeUndefined()
    expect(body.instructionSections).toEqual([{ name: 'Method', steps: [{ instruction: '' }] }])
  })
})
