import { useEffect, useState } from 'react'
import { t } from '../../i18n'
import { removeMark, setMark } from '../../marks'
import type { Mark } from '../../types'
import { Icon } from '../Icon'

/**
 * The toolbar's mark button: a click puts a mark on the page shown (the one read first of a spread) or takes it off,
 * and hovering shows its note to write and the work's marks to go to
 */
export function MarkControl({
  galleryKey,
  marks,
  page,
  onJump
}: {
  galleryKey: string
  marks: Mark[]
  /** The page a mark goes on (the one read first of those shown) */
  page: number
  onJump(page: number): void
}) {
  const here = marks.find((m) => m.page === page)
  const [note, setNote] = useState(here?.note ?? '')
  useEffect(() => setNote(here?.note ?? ''), [here?.note, page])
  const saveNote = () => {
    if (here && note !== (here.note ?? '')) void setMark(galleryKey, page, note)
  }
  return (
    <div className="bar-pop-ctl">
      <button
        className={`icon-btn ${here ? 'active' : ''}`}
        onClick={() => void (here ? removeMark(galleryKey, page) : setMark(galleryKey, page, note))}
        title={here ? t('viewer.unmark') : t('viewer.mark')}
      >
        <Icon name="flag" fill={!!here} />
      </button>
      <div className="bar-pop mark-pop">
        {here && (
          <input
            className="mark-note"
            value={note}
            placeholder={t('viewer.markNote')}
            onChange={(e) => setNote(e.target.value)}
            onBlur={saveNote}
            onKeyDown={(e) => {
              e.stopPropagation()
              if (e.key === 'Enter') {
                saveNote()
                e.currentTarget.blur()
              }
            }}
          />
        )}
        <span className="pop-label">{t('viewer.marksHere')}</span>
        {marks.length === 0 ? (
          <span className="muted small">{t('viewer.noMarks')}</span>
        ) : (
          <ul className="mark-list">
            {marks.map((m) => (
              <li key={m.page} className={m.page === page ? 'current' : ''} onClick={() => onJump(m.page)}>
                <span className="num">{m.page + 1}</span>
                <span className="mark-list-note">{m.note}</span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  )
}
