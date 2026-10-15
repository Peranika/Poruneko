import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { t } from '../../i18n'
import { loadJSON, saveJSON } from '../../storage'
import { Icon } from '../Icon'
import { preparePage, preparedPage, type PageFilters } from './pageFilters'
import { AnimationPlayer } from './animation'

const AUTO_RETRIES = 3

/** Wait this long after a size change before redrawing the filtered page (moire reduction, sharpening) (ms) */
const MOIRE_DELAY = 120

/** A page not loaded this long after it is shown gets its thumbnail in its place meanwhile (ms) */
const PLACEHOLDER_DELAY = 150

/**
 * A page image with loading state and retries.
 * The caller recreates it with a key when the page changes (resetting state here would make an image loaded instantly
 * from the zip or cache go back to "loading" after "done", leaving it hidden).
 * placeholder is the page's thumbnail: shown in its place while the page takes a while (a slow site, a large
 * picture), and replaced by the page once it has loaded
 */
export function PageImage({
  src,
  w,
  h,
  index,
  marker,
  filters,
  placeholder
}: {
  src: string
  w: number
  h: number
  index: number
  marker?: string
  /** Moire reduction and sharpening (undefined: none) */
  filters?: PageFilters
  placeholder?: string
}) {
  const [state, setState] = useState<'loading' | 'ok' | 'err'>('loading')
  // the thumbnail is asked for only when the page is not there at once (a page from the cbz or the cache never needs it)
  const [waited, setWaited] = useState(false)
  useEffect(() => {
    if (!placeholder) return
    const id = window.setTimeout(() => setWaited(true), PLACEHOLDER_DELAY)
    return () => window.clearTimeout(id)
  }, [placeholder])
  const showPlaceholder = !!placeholder && waited && state === 'loading'
  const [retry, setRetry] = useState(0)
  const timer = useRef(0)
  useEffect(() => () => window.clearTimeout(timer.current), [])
  // if already loaded (cached) at render, finish without waiting for the load event
  const imgRef = (el: HTMLImageElement | null) => {
    if (el?.complete && el.naturalWidth > 0 && state === 'loading') setState('ok')
  }

  // moire reduction and sharpening: a filtered copy drawn over the image (the image stays as the fallback). A page prepared ahead
  // is drawn before the first paint; otherwise it is made once the image has loaded. On a size change the old copy
  // stays, stretched, until the new one is drawn
  const canvas = useRef<HTMLCanvasElement>(null)
  const [smoothed, setSmoothed] = useState(false)
  const box = { w, h }
  // the filters as a value (a new object of the same filters does not redraw)
  const filtersKey = filters ? `${filters.moire ?? ''}/${filters.sharpen ?? ''}` : ''
  const draw = (bitmap: ImageBitmap | null): boolean => {
    const c = canvas.current
    if (!c || !bitmap) return false
    try {
      c.width = bitmap.width
      c.height = bitmap.height
      c.getContext('2d')!.drawImage(bitmap, 0, 0)
      return true
    } catch {
      return false // freed from the cache in the meantime
    }
  }
  useLayoutEffect(() => {
    if (!filters) return
    const ready = preparedPage(src, box, filters)
    if (ready !== undefined) setSmoothed(draw(ready))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [filtersKey, src, w, h])
  useEffect(() => {
    if (!filters || state !== 'ok') {
      if (!filters) setSmoothed(false)
      return
    }
    if (preparedPage(src, box, filters) !== undefined) return // drawn above
    let cancelled = false
    const run = () =>
      preparePage(src, box, filters)
        .then((bitmap) => !cancelled && setSmoothed(draw(bitmap)))
        .catch(() => !cancelled && setSmoothed(false))
    // the first drawing right away; later size changes wait until resizing settles
    const delay = smoothed ? window.setTimeout(run, MOIRE_DELAY) : (run(), 0)
    return () => {
      cancelled = true
      window.clearTimeout(delay)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [filtersKey, state, src, w, h])

  // it can fail under congestion, so refetch a few times automatically before showing the button
  const onError = () => {
    if (retry < AUTO_RETRIES) {
      timer.current = window.setTimeout(() => setRetry((r) => r + 1), 1500 * (retry + 1))
    } else {
      setState('err')
    }
  }
  return (
    <div className={`page ${state} ${marker ? 'marked' : ''}`} style={{ width: w, height: h }} data-index={index}>
      {marker && <span className="page-marker">{marker}</span>}
      {showPlaceholder && <img className="page-placeholder" src={placeholder} draggable={false} alt="" />}
      <img
        key={retry}
        ref={imgRef}
        src={retry ? `${src}?r=${retry}` : src}
        draggable={false}
        onLoad={() => setState('ok')}
        onError={onError}
        alt=""
        // hidden while the thumbnail stands in for it (a half-loaded page would show over it)
        style={smoothed || showPlaceholder ? { opacity: 0 } : undefined}
      />
      {filters && <canvas ref={canvas} className="page-smooth" style={smoothed ? undefined : { display: 'none' }} />}
      {state === 'loading' && <div className="spinner" />}
      {state === 'err' && (
        <button
          className="btn"
          onClick={(e) => {
            e.stopPropagation()
            setState('loading')
            setRetry((r) => r + 1)
          }}
        >
          <Icon name="refresh" size={14} /> {t('viewer.reload')}
        </button>
      )}
    </div>
  )
}

/** Remembered volume of the viewer's videos (muted too), the same for every work */
const VOLUME_KEY = 'viewer.volume'

/**
 * A page that is a video, played from the start when shown. It has no controls of its own: the viewer's toolbar
 * controls it (onElement hands the element over) and a click plays or pauses it (onToggle). It loops unless onEnded is given
 * (the slideshow then turns the page when it ends). A browser that does not let it play with sound (on another
 * device, through the remote) plays it muted; onStuck: it cannot play even so, or does not load
 */
export function PageVideo({
  src,
  w,
  h,
  index,
  marker,
  onEnded,
  onDuration,
  onStuck,
  onElement,
  onToggle
}: {
  src: string
  w: number
  h: number
  index: number
  marker?: string
  onEnded?(): void
  onDuration?(seconds: number): void
  onStuck?(): void
  onElement?(el: HTMLVideoElement | null): void
  /** It was played (true) or paused by a click on it */
  onToggle?(playing: boolean): void
}) {
  const [state, setState] = useState<'loading' | 'ok' | 'err'>('loading')
  const ref = useRef<HTMLVideoElement>(null)
  // muted because the browser would not play it with sound (not kept as the volume chosen)
  const autoMuted = useRef(false)
  const stuckRef = useRef(onStuck)
  stuckRef.current = onStuck
  useEffect(() => {
    const v = ref.current
    if (!v) return
    const saved = loadJSON<{ volume: number; muted: boolean } | null>(VOLUME_KEY, null)
    if (saved) {
      v.volume = Math.min(1, Math.max(0, saved.volume))
      v.muted = saved.muted
    }
    v.play().catch((e: unknown) => {
      if ((e as Error)?.name !== 'NotAllowedError') return
      if (v.muted) return void stuckRef.current?.()
      autoMuted.current = true
      v.muted = true
      v.play().catch(() => stuckRef.current?.())
    })
    onElement?.(v)
    return () => onElement?.(null)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])
  return (
    <div className={`page video ${state} ${marker ? 'marked' : ''}`} style={{ width: w, height: h }} data-index={index}>
      {marker && <span className="page-marker">{marker}</span>}
      <video
        ref={ref}
        src={src}
        autoPlay
        playsInline
        loop={!onEnded}
        preload="auto"
        onLoadedData={() => setState('ok')}
        onLoadedMetadata={(e) => Number.isFinite(e.currentTarget.duration) && onDuration?.(e.currentTarget.duration)}
        onError={() => {
          setState('err')
          onStuck?.()
        }}
        onEnded={onEnded}
        onVolumeChange={(e) => {
          if (autoMuted.current) return void (autoMuted.current = false)
          saveJSON(VOLUME_KEY, { volume: e.currentTarget.volume, muted: e.currentTarget.muted })
        }}
        onClick={(e) => {
          e.stopPropagation()
          const v = e.currentTarget
          onToggle?.(v.paused)
          void (v.paused ? v.play().catch(() => {}) : v.pause())
        }}
      />
      {state === 'loading' && <div className="spinner" />}
      {state === 'err' && (
        <button
          className="btn"
          onClick={(e) => {
            e.stopPropagation()
            setState('loading')
            ref.current?.load()
          }}
        >
          <Icon name="refresh" size={14} /> {t('viewer.reload')}
        </button>
      )}
    </div>
  )
}

/**
 * A page that is an animation: the work's frames, played by their times once all have loaded (the first is shown
 * as soon as it is there). Like a video it has no controls of its own: onElement hands its player to the toolbar, and
 * a click plays or pauses it. It loops unless onEnded is given (the slideshow then turns the page when it ends)
 */
export function PageAnimation({
  srcs,
  delays,
  w,
  h,
  index,
  marker,
  onEnded,
  onDuration,
  onElement,
  onToggle
}: {
  srcs: string[]
  delays: number[]
  w: number
  h: number
  index: number
  marker?: string
  onEnded?(): void
  onDuration?(seconds: number): void
  onElement?(player: AnimationPlayer | null): void
  /** It was played (true) or paused by a click on it */
  onToggle?(playing: boolean): void
}) {
  const canvas = useRef<HTMLCanvasElement>(null)
  const frames = useRef<HTMLImageElement[]>([])
  const [loaded, setLoaded] = useState(0)
  const [failed, setFailed] = useState(false)
  const [retry, setRetry] = useState(0)
  const draw = (i: number) => {
    const c = canvas.current
    const im = frames.current[i]
    if (!c || !im?.naturalWidth) return
    if (c.width !== im.naturalWidth || c.height !== im.naturalHeight) {
      c.width = im.naturalWidth
      c.height = im.naturalHeight
    }
    c.getContext('2d')?.drawImage(im, 0, 0)
  }
  const [player] = useState(() => new AnimationPlayer(delays, draw))
  useEffect(() => {
    onElement?.(player)
    return () => {
      player.dispose()
      onElement?.(null)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [player])
  player.loop = !onEnded
  useEffect(() => {
    if (!onEnded) return
    player.addEventListener('ended', onEnded)
    return () => player.removeEventListener('ended', onEnded)
  }, [player, onEnded])

  // load every frame (decoded, so playing never waits); the first is drawn as soon as it is there
  useEffect(() => {
    let cancelled = false
    setLoaded(0)
    setFailed(false)
    frames.current = srcs.map((src, i) => {
      const im = new Image()
      im.src = retry ? `${src}?r=${retry}` : src
      im.decode().then(
        () => {
          if (cancelled) return
          if (i === 0 && player.paused) draw(0)
          setLoaded((n) => n + 1)
        },
        () => !cancelled && setFailed(true)
      )
      return im
    })
    return () => {
      cancelled = true
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [srcs.join('\n'), retry])
  const ready = loaded === srcs.length
  useEffect(() => {
    if (!ready) return
    onDuration?.(player.duration)
    void player.play()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ready])

  return (
    <div
      className={`page video animation ${ready ? 'ok' : failed ? 'err' : 'loading'} ${marker ? 'marked' : ''}`}
      style={{ width: w, height: h }}
      data-index={index}
    >
      {marker && <span className="page-marker">{marker}</span>}
      <canvas
        ref={canvas}
        onClick={(e) => {
          e.stopPropagation()
          onToggle?.(player.paused)
          void (player.paused ? player.play() : player.pause())
        }}
      />
      {!ready && !failed && (
        <>
          <div className="spinner" />
          <span className="anim-progress">{t('viewer.framesLoaded', { n: loaded, total: srcs.length })}</span>
        </>
      )}
      {failed && (
        <button
          className="btn"
          onClick={(e) => {
            e.stopPropagation()
            setRetry((r) => r + 1)
          }}
        >
          <Icon name="refresh" size={14} /> {t('viewer.reload')}
        </button>
      )}
    </div>
  )
}
