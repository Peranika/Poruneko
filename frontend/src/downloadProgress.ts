import { formatBytes } from './components/viewer/usePredecode'
import type { DownloadState } from './types'

/** How far a download has got (0–1): the pages done, and how much of the videos being fetched is there */
export function downloadFraction(d: DownloadState): number {
  if (!d.total) return 0
  const part = d.bytesTotal ? Math.min(1, (d.bytes ?? 0) / d.bytesTotal) : 0
  return Math.min(1, (d.done + part) / d.total)
}

/** The pages done ("3/6"), with how much of the videos being fetched is there ("3/6 · 120 MB / 409 MB") */
export function downloadCount(d: DownloadState): string {
  const pages = `${d.done}/${d.total}`
  if (!d.bytes) return pages
  return `${pages} · ${formatBytes(d.bytes)}${d.bytesTotal ? ` / ${formatBytes(d.bytesTotal)}` : ''}`
}
