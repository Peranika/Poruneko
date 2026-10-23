import { normalizeText, workTagKey } from './bookmarkList'
import { readState } from './reads'
import type { Bookmark, Cond, SavedCond } from './types'

// Saved conditions: named among the groups of a tab of bookmarks (each tab its own), a group of the works that meet
// them. Kept in the settings; the screens read them from here (setSavedConds when the settings change)

/** The group a saved condition is shown as */
export const condGroup = (id: string): string => '__cond:' + id
export const isCondGroup = (group: string): boolean => group.startsWith('__cond:')

let saved: Record<string, SavedCond[]> = {}
/** The conditions of every tab (from the settings) */
export const setSavedConds = (all: Record<string, SavedCond[]> | undefined): void => {
  saved = all ?? {}
}
/** The conditions saved on a tab (space as in spaceOf) */
export const savedCondsOf = (space: string): SavedCond[] => saved[space] ?? []
/** The condition a group stands for (undefined when it is not one, or it was removed) */
export const condOfGroup = (space: string, group: string): SavedCond | undefined =>
  isCondGroup(group) ? savedCondsOf(space).find((c) => condGroup(c.id) === group) : undefined

const DAY = 86_400_000

/** Whether a work meets a condition */
export function meets(b: Bookmark, c: Cond, now = Date.now()): boolean {
  const tags = b.tags ?? []
  if (c.tags?.length && !c.tags.every((t) => tags.includes(t))) return false
  if (c.notTags?.length && c.notTags.some((t) => tags.includes(t))) return false
  if (c.workTags?.length) {
    const have = new Set((b.summary.tags ?? []).map((t) => workTagKey(t.ns, t.name)))
    if (!c.workTags.every((k) => have.has(k))) return false
  }
  if (c.creator) {
    const q = normalizeText(c.creator)
    const names = [b.creator.circle, ...b.creator.artists, ...b.summary.artists, ...b.summary.groups]
    if (q && !names.some((n) => n && normalizeText(n).includes(q))) return false
  }
  if (c.read) {
    const r = readState(b.key)
    const state = r?.read ? 'read' : r && r.page > 0 ? 'reading' : 'unread'
    if (state !== c.read) return false
  }
  const pages = b.summary.pageCount
  if (c.minPages && pages < c.minPages) return false
  if (c.maxPages && pages > c.maxPages) return false
  if (c.types?.length && !c.types.includes(b.summary.type)) return false
  if (c.series) {
    const inSeries = seriesKeys.has(b.key)
    if ((c.series === 'in') !== inSeries) return false
  }
  if (c.addedDays && now - b.addedAt > c.addedDays * DAY) return false
  if (c.saved) {
    const isSaved = b.download.status === 'done' || b.key.startsWith('file:')
    if ((c.saved === 'yes') !== isSaved) return false
  }
  if (c.minRating && (b.rating ?? 0) < c.minRating) return false
  return true
}

// the works in a series (set by the app state, as the series change)
let seriesKeys = new Set<string>()
export const setSeriesKeys = (keys: Set<string>): void => {
  seriesKeys = keys
}
