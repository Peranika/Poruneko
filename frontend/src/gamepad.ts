/*
 * Gamepad buttons as key presses: a gamepad tells nothing by events, so while one is connected its state is read
 * every frame, and each button that goes down is sent to the window as a PAD_EVENT with its combo ("Pad:A"), which
 * the key bindings take like a key. The directions (the D-pad and the sticks) repeat while held, as keys do.
 * Browsers give gamepads only to secure pages: a browser through the remote (http) has none
 */

/** The event a button press is sent as (detail: its combo) */
export const PAD_EVENT = 'poruneko-pad'

const PREFIX = 'Pad:'

/** Whether a combo is a gamepad button's */
export const isPadCombo = (combo: string): boolean => combo.startsWith(PREFIX)

/** The buttons of the standard mapping by index (an Xbox controller's names) */
const BUTTONS = ['A', 'B', 'X', 'Y', 'LB', 'RB', 'LT', 'RT', 'View', 'Menu', 'LS', 'RS', 'Up', 'Down', 'Left', 'Right', 'Home']

/** The sticks' directions: axis, sign, name */
const STICK_DIRS: [number, number, string][] = [
  [0, -1, 'LStickLeft'],
  [0, 1, 'LStickRight'],
  [1, -1, 'LStickUp'],
  [1, 1, 'LStickDown'],
  [2, -1, 'RStickLeft'],
  [2, 1, 'RStickRight'],
  [3, -1, 'RStickUp'],
  [3, 1, 'RStickDown']
]

/** How far a stick is pushed before it counts as pressed */
const STICK_ON = 0.6
/** How long a held direction waits before it repeats, and how often it then repeats (ms) */
const REPEAT_DELAY = 400
const REPEAT_EVERY = 120

const repeats = (name: string) => name === 'Up' || name === 'Down' || name === 'Left' || name === 'Right' || name.includes('Stick')

/** The names of what is held on a gamepad now */
function held(pad: Gamepad): string[] {
  const out: string[] = []
  pad.buttons.forEach((b, i) => {
    if (b.pressed && BUTTONS[i]) out.push(BUTTONS[i])
  })
  for (const [axis, sign, name] of STICK_DIRS) {
    if ((pad.axes[axis] ?? 0) * sign > STICK_ON) out.push(name)
  }
  return out
}

let stop: (() => void) | null = null
/** The pad chosen in the settings (empty: any) */
let chosen = ''

/** Whether this browser gives gamepads to the page (only to secure pages: not through the remote's http) */
export const padsReadable = (): boolean => typeof navigator.getGamepads === 'function' && window.isSecureContext

/** The pads connected now (each id once) */
export function connectedPads(): string[] {
  try {
    return [...new Set(navigator.getGamepads().flatMap((p) => (p?.connected ? [p.id] : [])))]
  } catch {
    return []
  }
}

/** Listens to pads being connected or disconnected; returns the function that stops listening */
export function onPadsChange(cb: () => void): () => void {
  window.addEventListener('gamepadconnected', cb)
  window.addEventListener('gamepaddisconnected', cb)
  return () => {
    window.removeEventListener('gamepadconnected', cb)
    window.removeEventListener('gamepaddisconnected', cb)
  }
}

/**
 * Starts or stops reading gamepads (the setting; nothing where the browser has no gamepads). id: the pad read (one
 * not connected, or none chosen: any)
 */
export function setGamepads(on: boolean, id = ''): void {
  chosen = id
  if (!on) {
    stop?.()
    stop = null
    return
  }
  if (stop || typeof navigator.getGamepads !== 'function') return
  // what was held at the last frame, by name: when it went down and when it was last sent. One controller is often
  // seen as two pads (through XInput and the other way), so a button is one press however many pads have it down
  const down = new Map<string, { since: number; sent: number }>()
  let frame = 0
  const send = (name: string) => window.dispatchEvent(new CustomEvent<string>(PAD_EVENT, { detail: PREFIX + name }))
  const poll = () => {
    frame = 0
    const now = performance.now()
    const pads = (() => {
      try {
        return navigator.getGamepads().filter((p): p is Gamepad => !!p && p.connected)
      } catch {
        return []
      }
    })()
    // the pad chosen, else the pads with the standard mapping when there are any (another way of seeing one numbers
    // its buttons otherwise)
    const mine = pads.filter((p) => p.id === chosen)
    const standard = mine.length ? mine : pads.filter((p) => p.mapping === 'standard')
    const seen = new Set<string>()
    // only while the window is in front (a press in another app is not for this one)
    if (document.hasFocus()) for (const pad of standard.length ? standard : pads) for (const name of held(pad)) seen.add(name)
    for (const name of seen) {
      const d = down.get(name)
      if (!d) {
        down.set(name, { since: now, sent: now })
        send(name)
      } else if (repeats(name) && now - d.since >= REPEAT_DELAY && now - d.sent >= REPEAT_EVERY) {
        d.sent = now
        send(name)
      }
    }
    for (const name of down.keys()) if (!seen.has(name)) down.delete(name)
    if (pads.length) frame = requestAnimationFrame(poll)
  }
  const wake = () => {
    if (!frame) frame = requestAnimationFrame(poll)
  }
  window.addEventListener('gamepadconnected', wake)
  // a pad connected before the page was opened is told once a button is pressed; one already known is read at once
  wake()
  stop = () => {
    window.removeEventListener('gamepadconnected', wake)
    cancelAnimationFrame(frame)
    frame = 0
  }
}

/** Listens to gamepad button presses; returns the function that stops listening */
export function onPad(cb: (combo: string, e: Event) => void, capture = false): () => void {
  const f = (e: Event) => cb((e as CustomEvent<string>).detail, e)
  window.addEventListener(PAD_EVENT, f, capture)
  return () => window.removeEventListener(PAD_EVENT, f, capture)
}

/** Display name of a gamepad combo ("Pad:LB" -> "LB") */
export const padLabel = (combo: string): string => combo.slice(PREFIX.length)
