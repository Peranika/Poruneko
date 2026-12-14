import { useEffect, useState } from 'react'
import { t } from '../../i18n'
import type { ViewerSettings } from '../../types'
import { Icon } from '../Icon'
import type { MediaLike } from './animation'
import { TimeLeftPicker, type TimeLeftPlaces } from './Slideshow'

/** Seconds as m:ss (h:mm:ss for an hour or more) */
function clock(sec: number): string {
  if (!Number.isFinite(sec) || sec < 0) sec = 0
  const s = Math.floor(sec % 60)
  const m = Math.floor(sec / 60) % 60
  const h = Math.floor(sec / 3600)
  const ss = String(s).padStart(2, '0')
  return h ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`
}

/**
 * The video shown, controlled from the viewer's toolbar in place of the page slider: play / pause, where it is
 * (the slider seeks), and sound. The video itself has no controls of its own, as the toolbar would cover them. An
 * animation's player works the same, without sound
 */
export function VideoControls({
  video,
  settings,
  onSettings
}: {
  video: MediaLike
  settings: ViewerSettings
  onSettings(p: Partial<ViewerSettings>): void
}) {
  const [, setTick] = useState(0)
  // seeking by the slider: the position follows the pointer until it is let go
  const [dragging, setDragging] = useState<number | null>(null)
  useEffect(() => {
    const update = () => setTick((n) => n + 1)
    const events = ['timeupdate', 'durationchange', 'play', 'pause', 'volumechange', 'loadedmetadata']
    for (const e of events) video.addEventListener(e, update)
    return () => {
      for (const e of events) video.removeEventListener(e, update)
    }
  }, [video])
  // the speed chosen (a video's own; an animation keeps its times)
  const rate = settings.videoRate || 1
  useEffect(() => {
    if (video.playbackRate !== undefined) video.playbackRate = rate
  }, [video, rate])
  // A-B repeat: from a to b over and over (forgotten with the video)
  const [loop, setLoop] = useState<{ a?: number; b?: number }>({})
  useEffect(() => setLoop({}), [video])
  useEffect(() => {
    const { a, b } = loop
    if (a === undefined || b === undefined || b <= a) return
    const check = () => {
      if (video.currentTime >= b || video.currentTime < a - 1) video.currentTime = a
    }
    video.addEventListener('timeupdate', check)
    return () => video.removeEventListener('timeupdate', check)
  }, [video, loop])
  const duration = Number.isFinite(video.duration) ? video.duration : 0
  const at = dragging ?? video.currentTime
  const toggle = () => void (video.paused ? video.play().catch(() => {}) : video.pause())
  const looping = loop.a !== undefined && loop.b !== undefined && loop.b > loop.a
  return (
    <div className="video-controls">
      <button className="icon-btn" onClick={toggle} title={video.paused ? t('viewer.videoPlay') : t('viewer.videoPause')}>
        <Icon name={video.paused ? 'play' : 'pause'} />
      </button>
      {/* where it is, with where its time left is shown on hover */}
      <div className="bar-pop-ctl">
        <span className={`video-time ${looping ? 'looping' : ''}`} tabIndex={0}>
          {clock(at)} / {clock(duration)}
          {rate !== 1 && <small className="video-rate">×{rate}</small>}
        </span>
        <div className="bar-pop video-pop">
          {video.playbackRate !== undefined && (
            <div className="pop-group">
              <span className="pop-label">{t('viewer.videoRate')}</span>
              <div className="seg full">
                {VIDEO_RATES.map((r) => (
                  <button key={r} className={rate === r ? 'active' : ''} onClick={() => onSettings({ videoRate: r })}>
                    ×{r}
                  </button>
                ))}
              </div>
            </div>
          )}
          <div className="pop-group">
            <span className="pop-label">{t('viewer.videoSeek')}</span>
            <div className="bar-pop-row">
              <SecondsInput
                label={t('viewer.videoSeekBack')}
                value={settings.videoSeekBack || 10}
                onChange={(n) => onSettings({ videoSeekBack: n })}
              />
              <SecondsInput
                label={t('viewer.videoSeekForward')}
                value={settings.videoSeekForward || 10}
                onChange={(n) => onSettings({ videoSeekForward: n })}
              />
            </div>
            <label className="check" title={t('viewer.videoPageKeysTitle')}>
              <input type="checkbox" checked={!!settings.videoPageKeys} onChange={(e) => onSettings({ videoPageKeys: e.target.checked })} />
              {t('viewer.videoPageKeys')}
            </label>
          </div>
          <div className="pop-group" title={t('viewer.videoLoopTitle')}>
            <span className="pop-label">
              {t('viewer.videoLoop')}
              {loop.a !== undefined && ` A ${clock(loop.a)}`}
              {loop.b !== undefined && ` – B ${clock(loop.b)}`}
            </span>
            <div className="seg full">
              <button className={loop.a !== undefined ? 'active' : ''} onClick={() => setLoop((l) => ({ ...l, a: video.currentTime }))}>
                {t('viewer.videoLoopA')}
              </button>
              <button className={loop.b !== undefined ? 'active' : ''} onClick={() => setLoop((l) => ({ ...l, b: video.currentTime }))}>
                {t('viewer.videoLoopB')}
              </button>
              <button disabled={loop.a === undefined && loop.b === undefined} onClick={() => setLoop({})}>
                {t('viewer.videoLoopClear')}
              </button>
            </div>
          </div>
          <TimeLeftPicker
            label={t('viewer.videoTimeLeft')}
            places={videoPlaces(settings)}
            onChange={(p) =>
              onSettings({
                ...(p.clock !== undefined && { videoClock: p.clock || 'off' }),
                ...(p.edge !== undefined && { videoEdge: p.edge }),
                ...(p.reverse !== undefined && { videoEdgeReverse: p.reverse }),
                ...(p.shrink !== undefined && { videoEdgeShrink: p.shrink })
              })
            }
          />
          <div className="pop-group">
            <span className="pop-label">{t('viewer.videoTimeFormat')}</span>
            <div className="seg full">
              {(['', 'mmss'] as const).map((f) => (
                <button
                  key={f}
                  className={(settings.videoClockFormat || '') === f ? 'active' : ''}
                  onClick={() => onSettings({ videoClockFormat: f })}
                >
                  {f ? t('viewer.videoTimeMmss') : t('viewer.videoTimeSecs')}
                </button>
              ))}
            </div>
          </div>
        </div>
      </div>
      <input
        className="slider"
        type="range"
        min={0}
        max={duration || 1}
        step={0.05}
        value={Math.min(at, duration || 1)}
        onChange={(e) => {
          const v = Number(e.target.value)
          setDragging(v)
          video.currentTime = v
        }}
        onPointerUp={(e) => {
          setDragging(null)
          // let go of the focus so the viewer's keys work again
          e.currentTarget.blur()
        }}
        onKeyUp={() => setDragging(null)}
      />
      {!video.silent && (
        <>
          <button
            className="icon-btn"
            onClick={() => (video.muted = !video.muted)}
            title={video.muted ? t('viewer.videoUnmute') : t('viewer.videoMute')}
          >
            <Icon name={video.muted || video.volume === 0 ? 'volumeOff' : 'volume'} />
          </button>
          <input
            className="slider video-volume"
            type="range"
            min={0}
            max={1}
            step={0.05}
            value={video.muted ? 0 : video.volume}
            title={t('viewer.videoVolume')}
            onChange={(e) => {
              video.volume = Number(e.target.value)
              video.muted = video.volume === 0
            }}
          />
        </>
      )}
    </div>
  )
}

/** The video's places for its time left in the settings */
const videoPlaces = (s: ViewerSettings): TimeLeftPlaces => ({
  clock: s.videoClock === 'off' ? '' : s.videoClock || 'bl',
  edge: s.videoEdge || '',
  reverse: !!s.videoEdgeReverse,
  shrink: !!s.videoEdgeShrink
})

/**
 * The time left of the video shown, out of the slideshow, where the settings say: in a corner while the toolbar is
 * hidden (showClock), with a ring of how far it has played, and as a bar along an edge. It follows the video as it
 * plays, pauses and is sought
 */
export function VideoTimeLeft({ video, settings, showClock }: { video: MediaLike; settings: ViewerSettings; showClock: boolean }) {
  const [, setTick] = useState(0)
  useEffect(() => {
    let frame = 0
    const update = () => setTick((n) => n + 1)
    // while playing: every frame, so the bar moves smoothly
    const loop = () => {
      update()
      frame = video.paused ? 0 : requestAnimationFrame(loop)
    }
    const onPlay = () => {
      if (!frame) frame = requestAnimationFrame(loop)
    }
    const events = ['timeupdate', 'durationchange', 'seeked', 'pause', 'loadedmetadata']
    for (const e of events) video.addEventListener(e, update)
    video.addEventListener('play', onPlay)
    if (!video.paused) onPlay()
    return () => {
      cancelAnimationFrame(frame)
      for (const e of events) video.removeEventListener(e, update)
      video.removeEventListener('play', onPlay)
    }
  }, [video])
  const duration = Number.isFinite(video.duration) ? video.duration : 0
  if (!duration) return null
  const done = Math.min(1, Math.max(0, video.currentTime / duration))
  const left = Math.max(0, Math.ceil(duration - video.currentTime))
  const { clock: corner, edge, reverse, shrink } = videoPlaces(settings)
  const text = settings.videoClockFormat === 'mmss' ? clock(left) : String(left)
  // up to three letters fit in the ring; longer ones in a pill
  const round = text.length <= 3
  return (
    <>
      {corner && showClock && (
        <div className={`slide-float at-${corner} ${round ? '' : 'pill'}`}>
          <span className={`slide-secs-num ${text.length >= 3 ? 'long' : ''}`}>{text}</span>
          {round && (
            <svg className="slide-ring" viewBox="0 0 32 32">
              <circle className="track" cx="16" cy="16" r="14.5" pathLength={100} />
              <circle className="fill still" cx="16" cy="16" r="14.5" pathLength={100} style={{ strokeDashoffset: 100 * (1 - done) }} />
            </svg>
          )}
        </div>
      )}
      {edge && (
        <div className={`slide-edge at-${edge} ${reverse ? 'reverse' : ''}`}>
          <i
            className="still"
            style={{ transform: `${edge === 'left' || edge === 'right' ? 'scaleY' : 'scaleX'}(${shrink ? 1 - done : done})` }}
          />
        </div>
      )}
    </>
  )
}

/** The speeds videos can play at */
export const VIDEO_RATES = [0.5, 0.75, 1, 1.25, 1.5, 2]

/** The next speed up (dir 1) or down (-1) from rate */
export function nextRate(rate: number, dir: 1 | -1): number {
  const i = VIDEO_RATES.findIndex((r) => r >= rate)
  const at = i < 0 ? VIDEO_RATES.length - 1 : i
  return VIDEO_RATES[Math.min(VIDEO_RATES.length - 1, Math.max(0, at + dir))]
}

/** A number of seconds (1 to 600), kept when it is a whole number */
function SecondsInput({ label, value, onChange }: { label: string; value: number; onChange(n: number): void }) {
  const [text, setText] = useState(String(value))
  useEffect(() => setText(String(value)), [value])
  return (
    <label className="video-secs">
      {label}
      <input
        inputMode="numeric"
        value={text}
        onChange={(e) => {
          setText(e.target.value)
          const n = Math.floor(Number(e.target.value))
          if (n >= 1 && n <= 600) onChange(n)
        }}
        onBlur={() => setText(String(value))}
      />
      {t('viewer.videoSecs')}
    </label>
  )
}
