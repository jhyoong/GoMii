import { expect, test } from 'vitest'
import { Icon, IconButton, Ring } from './icons'

const part = (ring: any) => ring.props.children[1].props['stroke-dasharray']

test('an icon has words, or is hidden from screen readers', () => {
  expect((Icon({ name: 'clock', label: 'Waits for you' }) as any).props).toMatchObject({ role: 'img', 'aria-label': 'Waits for you' })
  expect((Icon({ name: 'clock' }) as any).props['aria-hidden']).toBe(true)
})

test('a button with only an icon has its words', () => {
  expect((IconButton({ icon: 'send', label: 'Steer' }) as any).props).toMatchObject({ type: 'button', 'aria-label': 'Steer', title: 'Steer' })
})

test('the ring stays between empty and full', () => {
  expect([-1, 0, 34, 130].map((full) => part(Ring({ full })))).toEqual(['0 100', '0 100', '34 100', '100 100'])
})

// WebKit goes on turning a spinner that becomes another icon in place.
test('another icon is another element', () => {
  expect((Icon({ name: 'spinner' }) as any).key).not.toBe((Icon({ name: 'check' }) as any).key)
})

test('names of icons do not clash with other classes', () => {
  expect((Icon({ name: 'back' }) as any).props.class).toBe('icon icon-back')
})
