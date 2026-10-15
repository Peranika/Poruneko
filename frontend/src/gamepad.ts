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

/** Starts or stops reading gamepads (the setting; nothing where the browser has no gamepads) */
export function setGamepads(on: boolean): void {
  if (!on) {
    stop?.()
    stop = null
    return
  }
  if (stop || typeof navigator.getGamepads !== 'function') return
  // what was held at the last frame, by pad and name: when it went down and when it was last sent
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
    const seen = new Set<string>()
    // only while the window is in front (a press in another app is not for this one)
    if (document.hasFocus()) {
      for (const pad of pads) {
        for (const name of held(pad)) {
          const id = pad.index + '/' + name
          seen.add(id)
          const d = down.get(id)
          if (!d) {
            down.set(id, { since: now, sent: now })
            send(name)
          } else if (repeats(name) && now - d.since >= REPEAT_DELAY && now - d.sent >= REPEAT_EVERY) {
            d.sent = now
            send(name)
          }
        }
      }
    }
    for (const id of down.keys()) if (!seen.has(id)) down.delete(id)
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
