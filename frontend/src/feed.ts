import { api } from './api'
import { syncedMap } from './syncedMap'
import type { FeedStatus } from './types'

// How each site's Favorites feed stands (the works new since Favorites was last opened, the creators being taken in,
// checks under way): loaded once and followed through "feed:changed"

const statuses = syncedMap<FeedStatus>()

let started = false
/** Loads the statuses and follows their changes (once, at startup) */
export async function startFeed(): Promise<void> {
  if (started) return
  started = true
  api.onFeedChanged(({ site, status }) => statuses.put(site, status))
  await statuses.load(() => api.feedStatuses())
}

/** How a site's feed stands, following its changes (undefined: the site has none, or not loaded yet) */
export const useFeedStatus = (site: string): FeedStatus | undefined => statuses.use(site)
