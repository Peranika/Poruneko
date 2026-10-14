import { useSyncExternalStore } from 'react'
import { api } from './api'
import type { Mark, WorkMarks } from './types'

// Marks put in works in the viewer (pages with a note each), kept by the backend: loaded once and followed through
// "marks:changed". The work's page shows them too, and opens the viewer at one (jumpToMark)

let marks = new Map<string, Mark[]>()
const listeners = new Set<() => void>()
const notify = () => listeners.forEach((f) => f())
const none: Mark[] = []

let started = false
/** Loads the marks and follows their changes (once, at startup) */
export async function startMarks(): Promise<void> {
  if (started) return
  started = true
  api.onMarksChanged((m) => {
    marks = new Map(marks)
    if (m.marks.length) marks.set(m.key, m.marks)
    else marks.delete(m.key)
    notify()
  })
  const all = await api.allMarks().catch(() => ({}) as Record<string, WorkMarks>)
  // changes that came while loading are newer than what was loaded
  marks = new Map([...Object.entries(all ?? {}).map(([k, m]) => [k, m.marks] as [string, Mark[]]), ...marks])
  notify()
}

const subscribe = (f: () => void) => {
  listeners.add(f)
  return () => {
    listeners.delete(f)
  }
}

/** The marks of a work in page order, following their changes */
export const useMarks = (key: string): Mark[] => useSyncExternalStore(subscribe, () => marks.get(key) ?? none)

export const setMark = (key: string, page: number, note = ''): Promise<void> => api.setMark(key, page, note)
export const removeMark = (key: string, page: number): Promise<void> => api.removeMark(key, page)

// the viewer shown takes the work's page asking it to show a page (a mark chosen on the work's page)
let jumper: ((page: number) => void) | null = null
/** The viewer listens for pages to show (null when it closes) */
export const setMarkJumper = (f: ((page: number) => void) | null): void => {
  jumper = f
}
/** Shows a page in the viewer open beside (false when there is none) */
export const jumpToMark = (page: number): boolean => {
  if (!jumper) return false
  jumper(page)
  return true
}
