import type { Bookmark, GallerySummary } from './types'

/**
 * Versions of a work: a site may have a work again under another id (uploaded again, or with pages added). Two works
 * are versions of one when they are of the same site, have the same title and share a creator (an artist or a
 * circle); the backend tells them the same way (versions.go)
 */

const titleOf = (s: string) => s.toLowerCase().split(/\s+/).filter(Boolean).join(' ')
const keyOf = (site: string, title: string) => `${site}\u001f${titleOf(title)}`

function shareCreator(a: GallerySummary, b: GallerySummary): boolean {
  const names = new Set([...(a.artists ?? []), ...(a.groups ?? [])].map((n) => n.toLowerCase()))
  return [...(b.artists ?? []), ...(b.groups ?? [])].some((n) => names.has(n.toLowerCase()))
}

// the index of the bookmarks by site and title, made once for each map of bookmarks
const indexes = new WeakMap<Map<string, Bookmark>, Map<string, Bookmark[]>>()

function indexOf(bookmarks: Map<string, Bookmark>): Map<string, Bookmark[]> {
  let ix = indexes.get(bookmarks)
  if (!ix) {
    ix = new Map()
    for (const b of bookmarks.values()) {
      if (!b.summary?.title) continue
      const k = keyOf(b.summary.site, b.summary.title)
      ix.set(k, [...(ix.get(k) ?? []), b])
    }
    indexes.set(bookmarks, ix)
  }
  return ix
}

/** a bookmarked other version of a work (undefined for none, or when the work itself is bookmarked) */
export function bookmarkedVersion(s: GallerySummary, bookmarks: Map<string, Bookmark>): Bookmark | undefined {
  if (!s.title || bookmarks.has(s.key)) return undefined
  return indexOf(bookmarks)
    .get(keyOf(s.site, s.title))
    ?.find((b) => b.key !== s.key && shareCreator(b.summary, s))
}
