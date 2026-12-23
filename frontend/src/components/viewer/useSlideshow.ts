import { useCallback, useEffect, useRef, useState } from 'react'
import { imageUrl } from '../../api'
import { t } from '../../i18n'
import type { PageInfo, ViewerSettings } from '../../types'
import { pageFactor, viewFactor } from './pageComplexity'
import type { SlideTimerState } from './Slideshow'

/*
 * The viewer's slideshow: its timer (restarting when the page changes, waiting for a video to end, by how much there
 * is on the pages with the automatic interval), going on to the next work after the last page, and what its keys do
 * (starting / stopping, the interval), told with a short notice over the pages
 */

/**
 * When the slideshow moves on to the next work, the new viewer continues it. The time is kept so that a stale flag
 * (no next work, so nothing was opened) does not start a slideshow later
 */
let carriedAt = 0

/** Whether a viewer opening now continues the slideshow of the work before (asked once: it is forgotten) */
export function slideshowCarried(): boolean {
  const on = Date.now() - carriedAt < 10_000
  carriedAt = 0
  return on
}

export function useSlideshow({
  slideshow,
  setSlideshow,
  settings,
  onSettings,
  mode,
  page,
  pages,
  spreads,
  next,
  onNextWork,
  galleryKey,
  videos
}: {
  slideshow: boolean
  setSlideshow(on: boolean): void
  settings: ViewerSettings
  onSettings(p: Partial<ViewerSettings>): void
  mode: ViewerSettings['mode']
  page: number
  pages: PageInfo[]
  spreads: number[][]
  next(): void
  onNextWork?(): void
  galleryKey: string
  videos: Set<number>
}) {
  // a short notice over the pages (the slideshow interval after changing it by key)
  const [notice, setNotice] = useState<string | null>(null)
  const noticeTimer = useRef(0)
  const flash = useCallback((text: string) => {
    setNotice(text)
    window.clearTimeout(noticeTimer.current)
    noticeTimer.current = window.setTimeout(() => setNotice(null), 1200)
  }, [])
  // the latest interval, read by the key handler
  const slideSecondsRef = useRef(settings.slideSeconds || 5)
  slideSecondsRef.current = settings.slideSeconds || 5
  // start / stop by key, with the same notice as changing the interval
  const slideshowRef = useRef(slideshow)
  slideshowRef.current = slideshow
  const toggleSlideshow = useCallback(() => {
    const on = !slideshowRef.current
    setSlideshow(on)
    flash(on ? t('viewer.slideshowStarted', { n: slideSecondsRef.current }) : t('viewer.slideshowStopped'))
  }, [flash])
  const changeSlideSeconds = useCallback(
    (d: 1 | -1) => {
      const n = Math.min(3600, Math.max(1, slideSecondsRef.current + d))
      onSettings({ slideSeconds: n })
      flash(t('viewer.slideSecondsNow', { n }))
    },
    [onSettings, flash]
  )
  // jumpTo is declared below (scroll mode), so the slideshow reaches it through a ref
  const jumpToRef = useRef<(p: number) => void>(() => {})
  // the timer restarts whenever the page changes (also when turned by hand).
  // When it started and its length are kept so the time left shown anywhere (toolbar, corner) stays in step with it
  const [slideTimer, setSlideTimer] = useState<SlideTimerState>({ startedAt: 0, seconds: 5 })
  // while a video is shown the slideshow waits for it to end instead of the timer (the video reports its length
  // and its end through these, and that it will not play: the timer then goes on as for a picture)
  const videoEnded = useRef<(() => void) | null>(null)
  const videoLength = useRef<((seconds: number) => void) | null>(null)
  const videoStuck = useRef<((index: number) => void) | null>(null)
  useEffect(() => {
    if (!slideshow) return
    const base = Math.max(1, settings.slideSeconds || 5)
    let cancelled = false
    let id = 0
    const advance = () => {
      const at = spreads.findIndex((s) => s.includes(page))
      if (at < spreads.length - 1) {
        // in vertical scroll view each page is a spread of its own
        if (mode === 'scroll') jumpToRef.current(spreads[at + 1][0])
        else next()
      } else if (settings.slideNextWork && onNextWork) {
        carriedAt = Date.now()
        setSlideshow(false)
        onNextWork()
      } else {
        setSlideshow(false)
      }
    }
    const start = (seconds: number) => {
      if (cancelled) return
      setSlideTimer({ startedAt: Date.now(), seconds })
      id = window.setTimeout(advance, seconds * 1000)
    }
    const shown = mode === 'scroll' ? [page] : (spreads.find((s) => s.includes(page)) ?? [page])
    const shownVideo = shown.some((i) => videos.has(i))
    if (shownVideo) {
      videoEnded.current = () => !cancelled && advance()
      videoLength.current = (seconds) => !cancelled && setSlideTimer({ startedAt: Date.now(), seconds })
      videoStuck.current = (index) => {
        if (!shown.includes(index)) return
        videoStuck.current = null
        start(base)
      }
    } else if (!settings.slideAuto) {
      start(base)
    } else {
      // the interval follows how much there is on the shown pages (the set interval stands for a full view)
      const urls = shown.map((i) => imageUrl(galleryKey, i))
      void viewFactor(urls, mode === 'spread' ? 2 : 1).then((f) => start(Math.round(base * f * 10) / 10))
      // measure the next pages meanwhile so turning to them does not wait
      const last = Math.max(...shown)
      for (let i = last + 1; i <= last + 2 && i < pages.length; i++) void pageFactor(imageUrl(galleryKey, i))
    }
    return () => {
      cancelled = true
      window.clearTimeout(id)
      videoEnded.current = videoLength.current = videoStuck.current = null
    }
  }, [
    slideshow,
    page,
    mode,
    pages.length,
    spreads,
    next,
    settings.slideSeconds,
    settings.slideNextWork,
    settings.slideAuto,
    onNextWork,
    galleryKey,
    videos
  ])
  return { notice, flash, toggleSlideshow, changeSlideSeconds, jumpToRef, slideTimer, videoEnded, videoLength, videoStuck }
}
