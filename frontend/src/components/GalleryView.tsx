import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api, isFileKey, localDirOfKey, siteOfBookmark } from '../api'
import { openModeOf } from '../browseSpec'
import { errorText, t } from '../i18n'
import { buildKeymap } from '../keybindings'
import { bookmarkTitle, displayTitle } from '../labels'
import { useApp } from '../state'
import { loadPagePos, loadString, loadWorkMode, savePagePos, saveString, saveWorkMode } from '../storage'
import type { GalleryDetail, GallerySummary, MovedPages, ViewerSettings } from '../types'
import { historyOrigin, neighborWork, nextStartPage, openNextAt, type WorkSource } from '../workSequence'
import { GalleryInfo } from './GalleryInfo'
import { BookmarkButton } from './GalleryItem'
import { Icon } from './Icon'
import { RangePanel, type RangeSession } from './RangePanel'
import { ResizablePanel } from './ResizablePanel'
import { Viewer } from './viewer/Viewer'
import type { EdgeWork } from './viewer/EdgeWork'
import { useCompact } from '../useCompact'
import { resumePage } from '../reads'
import { hideRevealed } from '../useAutoReveal'

/** Default width of the info panel on the left */
const INFO_PANEL_WIDTH = 360

// flag to carry the full screen state over to the next gallery page when moving to the next/previous work
let carryImmersive = false
// whether we came via next/previous work (then "Auto full screen" is not used and the current state carries over)
let carrying = false
// whether that was by a key, a gesture or the slideshow (then the bars start hidden: nothing points at them)
let carryingQuietly = false

interface Props {
  galleryKey: string
  summary?: GallerySummary
  /** The list it was opened from (followed by next/previous work; bookmarks if absent) */
  from?: WorkSource
  onImmersive(v: boolean): void
}

/** Work types that open in spreads with the "spreads for manga" setting */

export function GalleryView({ galleryKey, summary, from, onImmersive }: Props) {
  const { nav, settings, updateSettings, bookmarks, series, toggleBookmark, toast } = useApp()
  const keymap = useMemo(() => buildKeymap(settings?.keybindings), [settings?.keybindings])
  const [detail, setDetail] = useState<GalleryDetail | null>(null)
  const [err, setErr] = useState<string | null>(null)
  // keep full screen when arriving via "next/previous work"
  const [immersive, setImmersive] = useState(() => carryImmersive)
  // on a phone the panel lies over the viewer: a work opens to its pages, and the info opens from the viewer's bar
  const compact = useCompact()
  const [panel, setPanel] = useState(() => !compact && loadString('gallery.panel', 'open') !== 'closed')
  const [panelWidth, setPanelWidth] = useState(INFO_PANEL_WIDTH)
  // state of the page range bookmark being entered (null when closed)
  const [rangeSession, setRangeSession] = useState<RangeSession | null>(null)
  // a page clicked in the viewer becomes the start/end (after choosing the start, choose the end)
  const pickRangePage = (i: number) =>
    setRangeSession((s) => {
      if (s?.picking === 'start') return { ...s, from: i, picking: s.to === undefined ? 'end' : null }
      if (s?.picking === 'end') return { ...s, to: i, picking: null }
      return s
    })
  const settingsRef = useRef(settings)
  settingsRef.current = settings
  const b = bookmarks.get(galleryKey)
  const s: GallerySummary | undefined = detail ?? summary ?? b?.summary

  useEffect(() => {
    api
      .gallery(galleryKey)
      .then((d) => {
        // the reading mode: the one chosen for this work, else if so set spreads for manga / doujinshi and single
        // pages for other works (openModeOf), else the one last used (shown before the viewer appears, so it does not switch after opening)
        const viewer = settingsRef.current?.viewer
        const mode = loadWorkMode(galleryKey) ?? (viewer?.spreadForManga ? openModeOf(d.type, d.site) : undefined)
        if (mode && mode !== viewer?.mode) updateSettings({ viewer: { mode } as ViewerSettings })
        setDetail(d)
        // the history lists every work opened in the viewer, with where it was opened from
        void api.addHistory(d, historyOrigin(from)).catch(() => {})
      })
      .catch((e) => setErr(errorText(e)))
  }, [galleryKey])

  const immRef = useRef(immersive)
  const arrivedByBookmarkNav = useRef(carrying)
  const arrivedQuietly = useRef(carryingQuietly)
  // the page it was opened at, if not where it was left (openNextAt)
  const arrivedAt = useRef(nextStartPage())
  useEffect(() => {
    carryImmersive = false
    carrying = false
    carryingQuietly = false
    openNextAt(undefined)
    // the title bar shown over the viewer goes too
    if (arrivedQuietly.current) hideRevealed()
  }, [])
  const toggleImmersive = useCallback(() => {
    const n = !immRef.current
    immRef.current = n
    setImmersive(n)
    onImmersive(n)
    void api.setFullscreen(n)
  }, [onImmersive])

  // with "Full screen when opened" in the settings, go full screen once the viewer can be shown
  const autoFullscreen = settings?.viewer.autoFullscreen ?? false
  const autoDone = useRef(false)
  useEffect(() => {
    if (!detail || autoDone.current) return
    autoDone.current = true
    if (autoFullscreen && !arrivedByBookmarkNav.current && !immRef.current) toggleImmersive()
  }, [detail, autoFullscreen, toggleImmersive])

  // leave full screen when leaving the page (kept when moving to the next/previous work)
  useEffect(
    () => () => {
      if (carryImmersive) return
      onImmersive(false)
      void api.setFullscreen(false)
    },
    [onImmersive]
  )

  // to the next/previous work. Opened from a list: that result's order (loading the neighboring page at its edges);
  // opened from bookmarks: the group and order selected on the Bookmarks screen
  const src: WorkSource = useMemo(
    () =>
      from ??
      (isFileKey(galleryKey)
        ? { kind: 'local', dir: localDirOfKey(galleryKey) ?? 0 }
        : { kind: 'bookmarks', site: b ? siteOfBookmark(b) : galleryKey.slice(0, galleryKey.indexOf(':')) }),
    [from, b, galleryKey]
  )
  // the neighboring work with its title, or why there is none
  const findWork = useCallback(
    async (dir: 1 | -1): Promise<EdgeWork | string> => {
      try {
        const next = await neighborWork(src, [...bookmarks.values()], series, galleryKey, dir)
        if (next === undefined) return t('gallery.notInList')
        if (next === 'end') {
          if (src.kind === 'bookmarks' && ![...bookmarks.keys()].some((k) => !isFileKey(k))) return t('gallery.noBookmarks')
          return dir > 0 ? t('gallery.lastWork') : t('gallery.firstWork')
        }
        const nb = bookmarks.get(next.key)
        return { work: next, title: nb ? bookmarkTitle(nb) : displayTitle(next) }
      } catch (e) {
        return t('gallery.nextFailed', { error: errorText(e) })
      }
    },
    [src, bookmarks, series, galleryKey]
  )
  // byButton: clicked on the screen (the bars are shown as usual); otherwise a key, a gesture or the slideshow.
  // The work opens at its first page, read before or not (atEnd: at its last page)
  const openWork = useCallback(
    (next: GallerySummary, byButton = false, atEnd = false) => {
      carryImmersive = immRef.current
      carrying = true
      carryingQuietly = !byButton
      openNextAt(atEnd ? 'end' : 0)
      nav.replace({ name: 'gallery', key: next.key, summary: next, from: src })
    },
    [src, nav]
  )
  const moving = useRef(false)
  const goWork = useCallback(
    async (dir: 1 | -1) => {
      if (moving.current) return
      moving.current = true
      try {
        const found = await findWork(dir)
        if (typeof found === 'string') toast(found)
        else openWork(found.work)
      } finally {
        moving.current = false
      }
    },
    [findWork, openWork, toast]
  )
  // a series read through as one: past a work's end on to the next at once, and back to the previous one's end
  const continuous = from?.kind === 'series' && !!from.continuous
  const edgeWork = useMemo(
    () => ({
      find: findWork,
      open: (work: GallerySummary, byButton: boolean, dir: 1 | -1) => openWork(work, byButton, continuous && dir < 0),
      seamless: continuous
    }),
    [findWork, openWork, continuous]
  )

  // when the gallery page closes, drop the unfinished loads (prefetching all pages)
  // so they do not slow down the next gallery (bookmark downloads continue)
  useEffect(() => () => void api.cancelViewerLoads(galleryKey), [galleryKey])

  // where the work is being read: kept by the backend (any device opens it there; its end makes it read), and on
  // this device as before
  const onPageChange = useCallback(
    (p: number, atEnd: boolean, total: number) => {
      savePagePos(galleryKey, p)
      void api.setReadPage(galleryKey, p, total, atEnd).catch(() => {})
    },
    [galleryKey]
  )
  // pages swapped in the viewer: remembered with the bookmark. Those of a work not bookmarked last while it is open,
  // and are remembered if it is bookmarked meanwhile
  const [moved, setMoved] = useState<MovedPages>()
  const bookmarked = !!b
  const saveMoved = useCallback(
    (m: MovedPages) => void api.setBookmarkPageOrder(galleryKey, m).catch((e) => toast(errorText(e))),
    [galleryKey, toast]
  )
  const onMoved = useCallback(
    (m: MovedPages) => {
      setMoved(m)
      if (bookmarked) saveMoved(m)
    },
    [bookmarked, saveMoved]
  )
  useEffect(() => {
    if (bookmarked && moved && Object.keys(moved).length) saveMoved(moved)
    // only when it becomes bookmarked: later changes are saved as they are made
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [bookmarked])
  // a mode chosen by the user (toolbar or keys) is remembered for this work
  const onViewerSettings = useCallback(
    (p: Partial<ViewerSettings>) => {
      if (p.mode) saveWorkMode(galleryKey, p.mode)
      updateSettings({ viewer: p as ViewerSettings })
    },
    [updateSettings, galleryKey]
  )

  return (
    <div className={`view gallery ${panel ? '' : 'panel-closed'}`}>
      <ResizablePanel
        className="info-pane"
        storageKey="gallery.panelWidth"
        defaultWidth={INFO_PANEL_WIDTH}
        min={280}
        max={720}
        onWidthChange={setPanelWidth}
        drawer={false}
      >
        <div className="info-panel">
          <GalleryInfo
            galleryKey={galleryKey}
            s={s}
            summary={summary}
            attachments={detail?.attachments}
            onRead={compact ? () => setPanel(false) : undefined}
          />
        </div>
      </ResizablePanel>

      <button
        className="panel-toggle"
        style={panel ? { left: panelWidth } : undefined}
        title={panel ? t('gallery.closePanel') : t('gallery.openPanel')}
        onClick={() => {
          if (!compact) saveString('gallery.panel', panel ? 'closed' : 'open')
          setPanel(!panel)
        }}
      >
        <Icon name={panel ? 'back' : 'forward'} size={14} />
      </button>

      <section className="viewer-wrap">
        {err ? (
          <div className="center error">
            <p>{t('gallery.loadFailed')}</p>
            <code>{err}</code>
          </div>
        ) : detail && settings ? (
          <Viewer
            galleryKey={galleryKey}
            pages={detail.pages}
            settings={settings.viewer}
            onSettings={onViewerSettings}
            immersive={immersive}
            onToggleImmersive={toggleImmersive}
            onClose={nav.back}
            initialPage={
              // the page it was opened at (the next or previous work: its start, or going back while reading a series
              // through: its end); shuffle play: its start; else where it was left
              arrivedAt.current === 'end'
                ? detail.pages.length - 1
                : (arrivedAt.current ?? (from?.kind === 'playlist' ? 0 : resumePage(galleryKey, () => loadPagePos(galleryKey))))
            }
            onPageChange={onPageChange}
            moved={moved ?? b?.pageOrder}
            onMoved={onMoved}
            extra={
              <>
                {compact && (
                  <button className="icon-btn" onClick={() => setPanel(true)} title={t('gallery.openPanel')}>
                    <Icon name="info" />
                  </button>
                )}
                <BookmarkButton s={detail} />
              </>
            }
            keymap={keymap}
            onToggleBookmark={() => void toggleBookmark(detail)}
            onNextWork={() => void goWork(1)}
            onPrevWork={() => void goWork(-1)}
            edgeWork={edgeWork}
            startHidden={arrivedQuietly.current}
            range={{
              active: rangeSession !== null,
              picking: rangeSession?.picking ?? null,
              from: rangeSession?.from,
              to: rangeSession?.to,
              onToggle: () => setRangeSession((s) => (s ? null : { picking: null })),
              onPick: pickRangePage,
              onCancelPick: () => setRangeSession((s) => s && { ...s, picking: null }),
              panel: rangeSession && (
                <RangePanel source={detail} session={rangeSession} onChange={setRangeSession} onClose={() => setRangeSession(null)} />
              )
            }}
          />
        ) : (
          <div className="center">
            <div className="spinner" />
          </div>
        )}
      </section>
    </div>
  )
}
