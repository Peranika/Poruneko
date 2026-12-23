import type { ReactNode, Ref } from 'react'
import type { ViewerSettings } from '../../types'
import { t } from '../../i18n'
import { Icon } from '../Icon'
import type { MediaLike } from './animation'
import { SlideshowControl, type SlideTimerState } from './Slideshow'
import { VideoControls } from './VideoControls'
import { MarkControl } from './MarkControl'
import type { Mark } from '../../types'

interface Props {
  barRef: Ref<HTMLDivElement>
  onMouseEnter(): void
  /** The page number shown ("3" or "3-4") */
  label: string
  pageCount: number
  /** Number of prefetched pages */
  prefetched: number
  predecodeInfo: string
  /** Where the page shown is in reading order (0-based), and going to another place by the slider */
  place: number
  onSeek(place: number): void
  onJump(page: number): void
  settings: ViewerSettings
  onSettings(p: Partial<ViewerSettings>): void
  onShift(): void
  /** Whether any page is shown alone via "Shift by one" */
  shifted: boolean
  onResetShift(): void
  /** Swapping the two pages of the spread: whether two are shown, and whether they are swapped */
  canSwap: boolean
  swapped: boolean
  onSwap(): void
  showThumbs: boolean
  onToggleThumbs(): void
  /** Buttons added at the right end of the toolbar */
  extra?: ReactNode
  /** Page range bookmark button (not shown if absent) */
  range?: { active: boolean; onToggle(): void }
  immersive: boolean
  onToggleImmersive(): void
  /** Whether the slideshow is running */
  slideshow: boolean
  onSlideshow(on: boolean): void
  slideTimer: SlideTimerState
  /** The video shown: the toolbar controls it in place of the page slider */
  video?: MediaLike | null
  /** The work's marks, the page a mark goes on (the one read first of those shown) and the work */
  marks: Mark[]
  markPage: number
  galleryKey: string
}

/** Toolbar at the bottom of the viewer (page position, view mode, display size, etc.) */
export function ViewerBar(props: Props) {
  const { settings, onSettings, pageCount, prefetched, range, immersive } = props
  const { mode } = settings
  const rtl = settings.direction === 'rtl'
  // back to the first page, at the end of the slider where the first page is (the right end when right-to-left)
  const toFirst = (
    <button
      className={`icon-btn to-first ${rtl ? 'rtl' : ''}`}
      onClick={() => props.onSeek(0)}
      disabled={props.place === 0}
      title={t('viewer.toFirst')}
    >
      <Icon name="toFirst" />
    </button>
  )
  return (
    <div ref={props.barRef} className="viewer-bar" onMouseEnter={props.onMouseEnter} onMouseOver={fitPop} onFocus={fitPop}>
      {/* left: things to do while reading | center: where you are | right: how pages are shown, bookmarks, the bar and the window */}
      <SlideshowControl
        settings={settings}
        onSettings={onSettings}
        running={props.slideshow}
        onRunning={props.onSlideshow}
        timer={props.slideTimer}
      />
      <button className={`icon-btn ${props.showThumbs ? 'active' : ''}`} onClick={props.onToggleThumbs} title={t('viewer.thumbs')}>
        <Icon name="grid" />
      </button>
      <MarkControl galleryKey={props.galleryKey} marks={props.marks} page={props.markPage} onJump={props.onJump} />
      <span className="bar-sep" />
      <div className="page-label" title={props.predecodeInfo}>
        {props.label} / {pageCount}
        {prefetched < pageCount && (
          <span className="prefetch" title={t('viewer.prefetching')}>
            {t('viewer.prefetch', { done: prefetched, total: pageCount })}
          </span>
        )}
      </div>
      {props.video ? (
        // a video's position and sound in place of the page slider (pages still turn by keys and clicks beside it)
        <VideoControls video={props.video} settings={settings} onSettings={onSettings} />
      ) : (
        <>
          {!rtl && toFirst}
          <input
            className="slider"
            type="range"
            min={0}
            max={Math.max(0, pageCount - 1)}
            value={props.place}
            style={{ direction: rtl ? 'rtl' : 'ltr' }}
            onChange={(e) => props.onSeek(Number(e.target.value))}
            // let go of the focus so the page keys turn pages again (not step the slider by one, ignoring spreads)
            onPointerUp={(e) => e.currentTarget.blur()}
          />
          {rtl && toFirst}
        </>
      )}
      <span className="bar-sep" />
      <div className="seg">
        {(['single', 'spread', 'scroll'] as const).map((m) => (
          <button key={m} className={mode === m ? 'active' : ''} onClick={() => onSettings({ mode: m })} title={t(`viewer.modes.${m}`)}>
            <Icon name={m} />
          </button>
        ))}
      </div>
      <DisplayControl
        settings={settings}
        onSettings={onSettings}
        onShift={props.onShift}
        shifted={props.shifted}
        onResetShift={props.onResetShift}
        canSwap={props.canSwap}
        swapped={props.swapped}
        onSwap={props.onSwap}
      />
      <LookControl settings={settings} onSettings={onSettings} />
      <span className="bar-sep" />
      {props.extra}
      {range && (
        <button className={`icon-btn ${range.active ? 'active' : ''}`} onClick={range.onToggle} title={t('viewer.rangeBookmark')}>
          <Icon name="bookmarkRange" />
        </button>
      )}
      <span className="bar-sep" />
      {/* pin: keep the bar shown with the pages above it, or let it hide over the pages */}
      <button
        className={`icon-btn pin-btn ${settings.barLocked ? 'active' : ''}`}
        onClick={() => onSettings({ barLocked: !settings.barLocked })}
        title={settings.barLocked ? t('viewer.unlockBar') : t('viewer.lockBar')}
      >
        <Icon name="pin" className={settings.barLocked ? '' : 'pin-off'} />
      </button>
      <button
        className="icon-btn"
        onClick={props.onToggleImmersive}
        title={immersive ? t('viewer.exitFullscreen') : t('viewer.fullscreen')}
      >
        <Icon name={immersive ? 'exitFullscreen' : 'fullscreen'} />
      </button>
    </div>
  )
}

/**
 * What is done to how the pages look, each off / weak / strong: shown together in the bar's picture-quality pop-up
 * (and in the settings). More such filters (upscaling...) go here
 */
const LOOK_FILTERS: { key: 'moire' | 'sharpen'; label: () => string; hint: () => string }[] = [
  { key: 'moire', label: () => t('settings.moire'), hint: () => t('settings.moireHint') },
  { key: 'sharpen', label: () => t('settings.sharpen'), hint: () => t('settings.sharpenHint') }
]
const LEVELS = [
  ['', () => t('settings.moireOff')],
  ['weak', () => t('settings.moireWeak')],
  ['strong', () => t('settings.moireStrong')]
] as const

/** The picture quality: moire reduction, sharpening (on while any is on) */
function LookControl({ settings, onSettings }: { settings: ViewerSettings; onSettings(p: Partial<ViewerSettings>): void }) {
  const on = LOOK_FILTERS.some((f) => settings[f.key])
  return (
    <div className="bar-pop-ctl">
      <button className={`icon-btn ${on ? 'active' : ''}`} title={t('viewer.look')}>
        <Icon name="image" />
      </button>
      <div className="bar-pop look-pop pop-right">
        {LOOK_FILTERS.map((f) => (
          <div key={f.key} className="pop-group" title={f.hint()}>
            <span className="pop-label">{f.label()}</span>
            <div className="seg full">
              {LEVELS.map(([level, label]) => (
                <button
                  key={level}
                  className={(settings[f.key] ?? '') === level ? 'active' : ''}
                  onClick={() => onSettings({ [f.key]: level } as Partial<ViewerSettings>)}
                >
                  {label()}
                </button>
              ))}
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}

/** How pages fit the screen, with their icons */
const FITS: [ViewerSettings['fit'], string][] = [
  ['contain', 'fitContain'],
  ['width', 'fitWidth'],
  ['height', 'fitHeight'],
  ['original', 'fitOriginal']
]

/**
 * Display settings shown on hover over a compact button: reading direction, cover alone, shift by one and swapping the
 * two pages (spreads), and how pages fit the screen. Keeps the toolbar short enough for narrow windows
 */
function DisplayControl({
  settings,
  onSettings,
  onShift,
  shifted,
  onResetShift,
  canSwap,
  swapped,
  onSwap
}: {
  settings: ViewerSettings
  onSettings(p: Partial<ViewerSettings>): void
  onShift(): void
  shifted: boolean
  onResetShift(): void
  canSwap: boolean
  swapped: boolean
  onSwap(): void
}) {
  const { mode, coverSingle, fit } = settings
  return (
    <div className="bar-pop-ctl">
      <button className={`icon-btn ${shifted || swapped ? 'active' : ''}`} title={t('viewer.display')}>
        <Icon name="display" />
      </button>
      <div className="bar-pop display-pop pop-right">
        <div className="pop-group">
          <span className="pop-label">{t('viewer.direction')}</span>
          <div className="seg full">
            {(['rtl', 'ltr'] as const).map((d) => (
              <button
                key={d}
                className={settings.direction === d ? 'active' : ''}
                onClick={() => onSettings({ direction: d })}
                title={t('viewer.directionTitle')}
              >
                <Icon name={d === 'rtl' ? 'dirRtl' : 'dirLtr'} size={16} />
                {t(`viewer.${d}Short`)}
              </button>
            ))}
          </div>
        </div>
        <div className="pop-group">
          <span className="pop-label">{t('viewer.fit')}</span>
          <div className="seg full">
            {FITS.map(([f, icon]) => (
              <button key={f} className={fit === f ? 'active' : ''} onClick={() => onSettings({ fit: f })} title={t(`viewer.fits.${f}`)}>
                <Icon name={icon} size={16} />
                {t(`viewer.fitsShort.${f}`)}
              </button>
            ))}
          </div>
        </div>
        {mode === 'spread' && (
          <div className="pop-group">
            <span className="pop-label">{t('viewer.spread')}</span>
            <div className="bar-pop-row">
              <button
                className={`toggle ${coverSingle ? 'on' : ''}`}
                onClick={() => onSettings({ coverSingle: !coverSingle })}
                title={t('viewer.coverSingleTitle')}
              >
                <Icon name="coverSingle" size={16} />
                {t('viewer.coverSingle')}
              </button>
              {/* one toggle: on while the spreads are shifted; pressing it then undoes the shifts */}
              <button
                className={`toggle ${shifted ? 'on' : ''}`}
                onClick={shifted ? onResetShift : onShift}
                title={shifted ? t('viewer.resetShiftTitle') : t('viewer.shiftTitle')}
              >
                <Icon name="shiftOne" size={16} />
                {t('viewer.shift')}
              </button>
              <button className={`toggle ${swapped ? 'on' : ''}`} onClick={onSwap} disabled={!canSwap} title={t('viewer.swapTitle')}>
                <Icon name="swapPages" size={16} />
                {t('viewer.swap')}
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  )
}

/** How far a popup keeps from the window's edges (px) */
const POP_MARGIN = 8

/**
 * Keeps the popup of the toolbar button being hovered (or focused) inside the window: one that would stick out on
 * the left or right is moved in, and one taller than the room above the toolbar gets a scroll bar
 */
function fitPop(e: React.SyntheticEvent) {
  const ctl = (e.target as HTMLElement).closest<HTMLElement>('.bar-pop-ctl')
  const pop = ctl?.querySelector<HTMLElement>(':scope > .bar-pop')
  if (!ctl || !pop) return
  // measured once it is shown (the hover shows it)
  requestAnimationFrame(() => {
    pop.style.translate = ''
    pop.style.maxHeight = ''
    pop.style.overflowY = ''
    const r = pop.getBoundingClientRect()
    if (r.width === 0) return
    const vw = document.documentElement.clientWidth
    const dx = r.left < POP_MARGIN ? POP_MARGIN - r.left : r.right > vw - POP_MARGIN ? vw - POP_MARGIN - r.right : 0
    if (dx) pop.style.translate = `${Math.round(dx)}px 0`
    const room = ctl.getBoundingClientRect().top - POP_MARGIN * 2
    if (r.height > room) {
      pop.style.maxHeight = `${Math.max(120, room)}px`
      pop.style.overflowY = 'auto'
    }
  })
}
