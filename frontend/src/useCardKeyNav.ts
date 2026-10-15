import { useEffect, type RefObject } from 'react'
import { onPad } from './gamepad'
import { buildKeymap, isTyping } from './keybindings'
import { useApp } from './state'

/**
 * Select and open works in a list (elements with data-card) with the keyboard, or a gamepad when it is turned on.
 * The arrow keys move to the work above, below, left or right as laid out on screen, and Enter opens it.
 * With nothing selected yet, it starts from the previously opened work (when coming back) or the first visible one.
 * Down at the bottom goes on to the next page (up at the top of a page shown alone, back to the one before)
 */
export function useCardKeyNav(container: RefObject<HTMLElement | null>) {
  const { nav, settings } = useApp()
  const state = nav.entryState
  const pad = !!settings?.gamepad
  const keybindings = settings?.keybindings
  useEffect(() => {
    // a move waiting for the next page to come
    let waiting = 0
    const stopWaiting = () => {
      window.clearInterval(waiting)
      waiting = 0
    }
    const select = (c: HTMLElement) => {
      c.focus({ preventScroll: true })
      // the frame shows for keys (:focus-visible), not for a gamepad, which the browser does not count as one
      if (byPad) document.documentElement.dataset.pad = ''
      c.scrollIntoView({ block: 'nearest', inline: 'nearest' })
    }
    /** Does an action of the list (false: nothing to do here) */
    let byPad = false
    const act = (action: 'up' | 'down' | 'left' | 'right' | 'open', pad = false): boolean => {
      byPad = pad
      const root = container.current
      if (!root) return false
      if (document.querySelector('.modal-backdrop')) return false // not used while a dialog is open
      const cards = [...root.querySelectorAll<HTMLElement>('[data-card]')]
      if (!cards.length) return false
      const current = (document.activeElement as HTMLElement | null)?.closest<HTMLElement>('[data-card]')
      const focused = current && root.contains(current) ? current : null
      stopWaiting()
      if (action === 'open') {
        if (!focused) return false
        state.cardKey = focused.dataset.card
        focused.click()
        return true
      }
      const next = focused ? neighbor(cards, focused, action) : startCard(root, cards, state.cardKey)
      if (next) select(next)
      else if (focused && (action === 'down' || action === 'up')) turnPage(root, focused, action)
      return true
    }
    /** At the end of the list: the next page (or the one before), and on to its work once it comes */
    const turnPage = (root: HTMLElement, from: HTMLElement, dir: 'up' | 'down') => {
      const button = root.querySelector<HTMLButtonElement>(`[data-nav="${dir === 'down' ? 'next' : 'prev'}"]:not(:disabled)`)
      if (button) button.click()
      else if (dir === 'down') {
        // pages that load when the end comes near
        const scroller = root.closest<HTMLElement>('.scroll') ?? root
        scroller.scrollTop = scroller.scrollHeight
      } else return
      const started = Date.now()
      waiting = window.setInterval(() => {
        const cards = [...root.querySelectorAll<HTMLElement>('[data-card]')]
        // a page shown alone is replaced: its first (or last) work; pages stacked: the work below
        const to = from.isConnected ? neighbor(cards, from, dir) : dir === 'down' ? cards[0] : cards[cards.length - 1]
        if (to) select(to)
        if (to || Date.now() - started > 10_000) stopWaiting()
      }, 100)
    }
    const onKey = (e: KeyboardEvent) => {
      if (isTyping(e) || e.altKey || e.ctrlKey || e.metaKey) return
      const action = ({ ArrowUp: 'up', ArrowDown: 'down', ArrowLeft: 'left', ArrowRight: 'right', Enter: 'open' } as const)[
        e.key as 'ArrowUp'
      ]
      if (action && act(action)) e.preventDefault()
    }
    window.addEventListener('keydown', onKey)
    // the frame of a gamepad goes with the mouse or keys
    const notPad = () => delete document.documentElement.dataset.pad
    window.addEventListener('pointerdown', notPad, true)
    window.addEventListener('keydown', notPad, true)
    // the gamepad's buttons as bound
    const listKeys = buildKeymap(keybindings, true)
    const LIST_ACTIONS = { listUp: 'up', listDown: 'down', listLeft: 'left', listRight: 'right', listOpen: 'open' } as const
    const offPad = pad
      ? onPad((combo) => {
          const a = listKeys.get(combo) as keyof typeof LIST_ACTIONS | undefined
          if (a && a in LIST_ACTIONS) act(LIST_ACTIONS[a], true)
        })
      : () => {}
    return () => {
      window.removeEventListener('keydown', onKey)
      window.removeEventListener('pointerdown', notPad, true)
      window.removeEventListener('keydown', notPad, true)
      offPad()
      stopWaiting()
    }
  }, [container, state, pad, keybindings])
}

type Dir = 'up' | 'down' | 'left' | 'right'

/** The work to select first (the previously opened one if visible, else the first visible one) */
function startCard(root: HTMLElement, cards: HTMLElement[], lastKey: unknown): HTMLElement | undefined {
  const last = typeof lastKey === 'string' ? cards.find((c) => c.dataset.card === lastKey) : undefined
  if (last) return last
  const view = root.getBoundingClientRect()
  return cards.find((c) => c.getBoundingClientRect().bottom > view.top) ?? cards[0]
}

/** The nearest work in direction dir (preferring the same row or column) */
function neighbor(cards: HTMLElement[], from: HTMLElement, dir: Dir): HTMLElement | undefined {
  const r = from.getBoundingClientRect()
  const cx = (r.left + r.right) / 2
  const cy = (r.top + r.bottom) / 2
  let best: HTMLElement | undefined
  let bestScore = Infinity
  for (const c of cards) {
    if (c === from) continue
    const b = c.getBoundingClientRect()
    const x = (b.left + b.right) / 2
    const y = (b.top + b.bottom) / 2
    let main: number // distance in the direction of travel (only positive values are candidates)
    let cross: number // sideways offset
    if (dir === 'right') [main, cross] = [x - cx, Math.abs(y - cy)]
    else if (dir === 'left') [main, cross] = [cx - x, Math.abs(y - cy)]
    else if (dir === 'down') [main, cross] = [y - cy, Math.abs(x - cx)]
    else [main, cross] = [cy - y, Math.abs(x - cx)]
    if (main <= 1) continue
    // left/right only within the same row (within half the height); up/down weigh sideways offset heavily to prefer straight above/below
    if ((dir === 'left' || dir === 'right') && cross > r.height / 2) continue
    const score = main + cross * 3
    if (score < bestScore) {
      bestScore = score
      best = c
    }
  }
  // left/right at the end of a row goes to the previous/next work (last of the previous row, first of the next row)
  if (!best && (dir === 'left' || dir === 'right')) {
    const i = cards.indexOf(from)
    best = cards[dir === 'right' ? i + 1 : i - 1]
  }
  return best
}
