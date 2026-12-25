import type { IconName } from './icons'
import { exact } from './text'
import type { Tool } from './transcript'

// A Map: a model can call a tool "constructor".
const ICONS = new Map<string, IconName>([
  ['shell', 'terminal'],
  ['read', 'file'],
  ['write', 'file'],
  ['edit', 'pencil'],
  ['web_fetch', 'globe'],
  ['web_search', 'search'],
  ['subagent', 'person'],
  ['question', 'question'],
  ['skill', 'book'],
])
const MAIN = ['command', 'path', 'url', 'query', 'task', 'pattern']

/** The fields of a call, or undefined when its input is not an object. */
export function fields(input: string): [string, unknown][] | undefined {
  try {
    const v = JSON.parse(input)
    return v && typeof v === 'object' ? Object.entries(v) : undefined
  } catch {
    return undefined
  }
}

/** A call in one line. It has a name when the icon does not say which tool it is. */
export function toolLine(tool: Tool): { icon: IconName; name?: string; line: string } {
  const all = fields(tool.input)
  const main = all?.find(([name]) => MAIN.includes(name))?.[1]
  const questions = all?.find(([name]) => name === 'questions')?.[1]
  const asked = Array.isArray(questions) ? questions[0]?.question : undefined
  const line = exact(([main, asked].find((v) => typeof v === 'string') ?? tool.input).slice(0, 200))
  const icon = ICONS.get(tool.name)
  return icon ? { icon, line } : { icon: 'wrench', name: exact(tool.name), line }
}

export function toolState(tool: Tool, live: boolean): 'failed' | 'done' | 'did not run' | 'running' | 'next' {
  if (tool.result !== undefined) return tool.failed ? 'failed' : 'done'
  if (!live) return 'did not run'
  return tool.started ? 'running' : 'next'
}
