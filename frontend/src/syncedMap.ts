import { useSyncExternalStore } from 'react'

/*
 * Values the backend keeps by key (how far works were read, their marks, the sites' feeds), held apart from the app
 * state: loaded once, then followed through the backend's events. A component follows only the key it shows, so a
 * change of one work does not draw every card again
 */

export interface SyncedMap<V> {
  /** The value of a key now (undefined: none, or not loaded yet) */
  get(key: string): V | undefined
  /** Every value now */
  all(): Map<string, V>
  /** A value came from the backend (undefined: the key has none any more) */
  put(key: string, value: V | undefined): void
  /** Loads every value; changes that came while loading are newer and stay */
  load(loader: () => Promise<Record<string, V> | null | undefined>): Promise<void>
  /** The value of a key, following its changes */
  use(key: string): V | undefined
  /** Every value, following the changes */
  useAll(): Map<string, V>
}

export function syncedMap<V>(): SyncedMap<V> {
  let map = new Map<string, V>()
  const listeners = new Set<() => void>()
  const notify = () => listeners.forEach((f) => f())
  const subscribe = (f: () => void) => {
    listeners.add(f)
    return () => {
      listeners.delete(f)
    }
  }
  return {
    get: (key) => map.get(key),
    all: () => map,
    put(key, value) {
      map = new Map(map)
      if (value === undefined) map.delete(key)
      else map.set(key, value)
      notify()
    },
    async load(loader) {
      const all = await loader().catch(() => null)
      map = new Map([...Object.entries(all ?? {}), ...map])
      notify()
    },
    use: (key) => useSyncExternalStore(subscribe, () => map.get(key)),
    useAll: () => useSyncExternalStore(subscribe, () => map)
  }
}
