import { expect, test } from 'vitest'
import type { Group, Listed, Project, State } from './api'
import { arrange, short } from './sessions'

test('short times', () => {
  const now = new Date(2026, 11, 24, 12, 0)
  const at = (minutes: number) => short(new Date(now.getTime() - minutes * 60_000), now)
  expect([-5, 0.5, 1, 59, 60, 23 * 60, 24 * 60, 6 * 1440].map(at)).toEqual(['now', 'now', '1 min', '59 min', '1 h', '23 h', '1 d', '6 d'])
  expect(at(7 * 1440)).toBe('Dec 17')
  expect(at(365 * 1440)).toBe('Dec 24, 2025')
})

const project = (path: string, name = path) => ({ path, name, models: [], defaultModel: '' }) as Project
const session = (id: string, more: Partial<Listed> = {}) => ({ id, title: id, lastActive: '', parked: false, live: false, ...more }) as Listed
const none = { process: 'none' } as State

test('sessions that wait come first and leave their project', () => {
  const groups: Group[] = [
    { project: 'a', total: 2, sessions: [session('s1', { parked: true }), session('s2')] },
    { project: 'b', total: 9, sessions: [session('s3', { live: true })] },
  ]
  const { waits, rest } = arrange([project('a'), project('b')], groups, { ...none, session: 's3', process: 'waiting' })
  expect(waits.map((w) => [w.s.id, w.project])).toEqual([['s1', 'a'], ['s3', 'b']])
  expect(rest.map((r) => r.sessions.map((s) => s.id))).toEqual([['s2'], []])
  expect(rest[0]).toMatchObject({ total: 2, loaded: 2 })
  expect(rest[1]).toMatchObject({ total: 9, loaded: 1 })
})

test('a project without a group has no sessions to count', () => {
  expect(arrange([project('a')], [], none).rest).toEqual([{ project: project('a'), showPath: false, total: undefined, loaded: 0, sessions: [] }])
})

test('projects with the same name show their path', () => {
  const { rest } = arrange([project('/x/app', 'app'), project('/y/app', 'app'), project('/x/web', 'web')], [], none)
  expect(rest.map((r) => r.showPath)).toEqual([true, true, false])
})
