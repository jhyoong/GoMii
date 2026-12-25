import { expect, test } from 'vitest'
import { sendWords } from './composer'

test('what Send does', () => {
  const p = { running: false, child: false, steer: false, queued: false }
  expect(sendWords(p)).toEqual({ label: 'Send', placeholder: 'Message' })
  expect(sendWords({ ...p, queued: true })).toEqual({ label: 'Send all', placeholder: 'Message, or send the queue' })
  expect(sendWords({ ...p, running: true })).toEqual({ label: 'Steer', placeholder: 'Steer the run' })
  expect(sendWords({ ...p, running: true, queued: true })).toEqual({ label: 'Steer', placeholder: 'Steer the run' })
  expect(sendWords({ ...p, running: true, steer: true })).toEqual({ label: 'Queue', placeholder: 'Queue for after this run' })
  expect(sendWords({ ...p, running: true, child: true })).toEqual({ label: 'Steer', placeholder: 'Message for the subagent' })
})
