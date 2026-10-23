import { useState } from 'react'
import { t } from '../i18n'
import type { Cond, SavedCond } from '../types'
import { Modal } from './Modal'

/**
 * Making or changing a saved condition: its name and what its works all have. The user's tags cycle through
 * "has" / "has not" / either with each click; the other fields left empty do not narrow
 */
export function CondEditor({
  initial,
  tags,
  types,
  onSave,
  onRemove,
  onClose
}: {
  /** The condition changed (none: a new one) */
  initial?: SavedCond
  /** The user's tags on the tab, and the work types there */
  tags: string[]
  types: string[]
  onSave(c: SavedCond): void
  onRemove?(): void
  onClose(): void
}) {
  const [name, setName] = useState(initial?.name ?? '')
  const [c, setC] = useState<Cond>(initial?.cond ?? {})
  const [workTags, setWorkTags] = useState((initial?.cond.workTags ?? []).join(', '))
  const set = (p: Partial<Cond>) => setC((x) => ({ ...x, ...p }))
  const num = (v: string) => (Number(v) > 0 ? Math.floor(Number(v)) : undefined)
  // a tag: had, not had, or either
  const tagState = (tag: string) => (c.tags?.includes(tag) ? 'yes' : c.notTags?.includes(tag) ? 'no' : '')
  const cycleTag = (tag: string) => {
    const s = tagState(tag)
    const tagsNow = (c.tags ?? []).filter((x) => x !== tag)
    const notNow = (c.notTags ?? []).filter((x) => x !== tag)
    if (s === '') set({ tags: [...tagsNow, tag], notTags: notNow })
    else if (s === 'yes') set({ tags: tagsNow, notTags: [...notNow, tag] })
    else set({ tags: tagsNow, notTags: notNow })
  }
  const save = () => {
    const wt = workTags
      .split(/[,、]/)
      .map((x) => x.trim())
      .filter(Boolean)
    onSave({
      id: initial?.id ?? Math.random().toString(36).slice(2, 10),
      name: name.trim() || t('conds.untitled'),
      cond: { ...c, workTags: wt.length ? wt : undefined }
    })
  }
  return (
    <Modal
      title={initial ? t('conds.editTitle') : t('conds.newTitle')}
      onClose={onClose}
      className="cond-editor"
      footer={
        <>
          {onRemove && (
            <button className="btn ghost" onClick={onRemove}>
              {t('conds.remove')}
            </button>
          )}
          <div className="spacer" />
          <button className="btn ghost" onClick={onClose}>
            {t('common.cancel')}
          </button>
          <button className="btn primary" onClick={save}>
            {t('conds.save')}
          </button>
        </>
      }
    >
      <label className="row-setting">
        <span>{t('conds.name')}</span>
        <input value={name} autoFocus onChange={(e) => setName(e.target.value)} />
      </label>
      {tags.length > 0 && (
        <div className="row-setting cond-tags">
          <span>
            {t('conds.tags')}
            <small className="muted">{t('conds.tagsHint')}</small>
          </span>
          <div className="cond-chips">
            {tags.map((tag) => (
              <button key={tag} className={`chip cond-tag ${tagState(tag)}`} onClick={() => cycleTag(tag)}>
                {tagState(tag) === 'no' ? '−' : tagState(tag) === 'yes' ? '+' : ''}
                {tag}
              </button>
            ))}
          </div>
        </div>
      )}
      <label className="row-setting">
        <span>
          {t('conds.workTags')}
          <small className="muted">{t('conds.workTagsHint')}</small>
        </span>
        <input value={workTags} onChange={(e) => setWorkTags(e.target.value)} />
      </label>
      <label className="row-setting">
        <span>{t('conds.creator')}</span>
        <input value={c.creator ?? ''} onChange={(e) => set({ creator: e.target.value || undefined })} />
      </label>
      <label className="row-setting">
        <span>{t('conds.read')}</span>
        <select value={c.read ?? ''} onChange={(e) => set({ read: (e.target.value || undefined) as Cond['read'] })}>
          <option value="">{t('conds.any')}</option>
          <option value="unread">{t('conds.unread')}</option>
          <option value="reading">{t('conds.reading')}</option>
          <option value="read">{t('conds.readDone')}</option>
        </select>
      </label>
      <div className="row-setting">
        <span>{t('conds.pages')}</span>
        <span className="cond-range">
          <input inputMode="numeric" value={c.minPages ?? ''} onChange={(e) => set({ minPages: num(e.target.value) })} />
          〜
          <input inputMode="numeric" value={c.maxPages ?? ''} onChange={(e) => set({ maxPages: num(e.target.value) })} />
        </span>
      </div>
      {types.length > 1 && (
        <div className="row-setting cond-tags">
          <span>{t('conds.types')}</span>
          <div className="cond-chips">
            {types.map((ty) => (
              <button
                key={ty}
                className={`chip cond-tag ${c.types?.includes(ty) ? 'yes' : ''}`}
                onClick={() => {
                  const now = c.types ?? []
                  const next = now.includes(ty) ? now.filter((x) => x !== ty) : [...now, ty]
                  set({ types: next.length ? next : undefined })
                }}
              >
                {ty}
              </button>
            ))}
          </div>
        </div>
      )}
      <label className="row-setting">
        <span>{t('conds.series')}</span>
        <select value={c.series ?? ''} onChange={(e) => set({ series: (e.target.value || undefined) as Cond['series'] })}>
          <option value="">{t('conds.any')}</option>
          <option value="in">{t('conds.inSeries')}</option>
          <option value="out">{t('conds.notInSeries')}</option>
        </select>
      </label>
      <div className="row-setting">
        <span>{t('conds.added')}</span>
        <span className="cond-range">
          <input inputMode="numeric" value={c.addedDays ?? ''} onChange={(e) => set({ addedDays: num(e.target.value) })} />
          {t('conds.daysWithin')}
        </span>
      </div>
      <label className="row-setting">
        <span>{t('conds.saved')}</span>
        <select value={c.saved ?? ''} onChange={(e) => set({ saved: (e.target.value || undefined) as Cond['saved'] })}>
          <option value="">{t('conds.any')}</option>
          <option value="yes">{t('conds.savedYes')}</option>
          <option value="no">{t('conds.savedNo')}</option>
        </select>
      </label>
      <label className="row-setting">
        <span>{t('conds.rating')}</span>
        <select value={c.minRating ?? ''} onChange={(e) => set({ minRating: num(e.target.value) })}>
          <option value="">{t('conds.any')}</option>
          {[1, 2, 3, 4, 5].map((n) => (
            <option key={n} value={n}>
              {t('conds.ratingAtLeast', { n })}
            </option>
          ))}
        </select>
      </label>
    </Modal>
  )
}
