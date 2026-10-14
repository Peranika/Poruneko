import { api } from './api'
import { syncedMap } from './syncedMap'
import type { Mark } from './types'

// Marks put in works in the viewer (pages with a note each), kept by the backend: loaded once and followed through
// "marks:changed". The work's page shows them too, and opens the viewer at one (jumpToMark)

const marks = syncedMap<Mark[]>()
const none: Mark[] = []

let started = false
/** Loads the marks and follows their changes (once, at startup) */
export async function startMarks(): Promise<void> {
  if (started) return
  started = true
  api.onMarksChanged((m) => marks.put(m.key, m.marks.length ? m.marks : undefined))
  await marks.load(async () => {
    const all = await api.allMarks()
    return Object.fromEntries(Object.entries(all ?? {}).map(([k, m]) => [k, m.marks]))
  })
}

/** The marks of a work in page order, following their changes */
export const useMarks = (key: string): Mark[] => marks.use(key) ?? none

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
