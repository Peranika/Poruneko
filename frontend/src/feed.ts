import { useSyncExternalStore } from 'react'
import { api } from './api'
import type { FeedStatus } from './types'

// How each site's Favorites feed stands (the works new since Favorites was last opened, the creators being taken in,
// checks under way): loaded once and followed through "feed:changed"

let statuses = new Map<string, FeedStatus>()
const listeners = new Set<() => void>()
const notify = () => listeners.forEach((f) => f())

let started = false
/** Loads the statuses and follows their changes (once, at startup) */
export async function startFeed(): Promise<void> {
  if (started) return
  started = true
  api.onFeedChanged(({ site, status }) => {
    statuses = new Map(statuses).set(site, status)
    notify()
  })
  const all = await api.feedStatuses().catch(() => ({}))
  // changes that came while loading are newer than what was loaded
  statuses = new Map([...Object.entries(all ?? {}), ...statuses])
  notify()
}

const subscribe = (f: () => void) => {
  listeners.add(f)
  return () => {
    listeners.delete(f)
  }
}

/** How a site's feed stands, following its changes (undefined: the site has none, or not loaded yet) */
export const useFeedStatus = (site: string): FeedStatus | undefined => useSyncExternalStore(subscribe, () => statuses.get(site))
