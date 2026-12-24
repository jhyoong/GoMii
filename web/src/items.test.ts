import { expect, test } from 'vitest'
import { ItemView } from './items'

const view = (text: string) => (ItemView as any).type({ item: { kind: 'text', text }, session: 's', live: false })

test('text with nothing in it takes no room', () => {
  expect(view('\n\n')).toBeNull()
  expect(view('hi')).not.toBeNull()
})
