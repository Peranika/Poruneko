import { t } from '../../i18n'
import { useApp } from '../../state'

/** Where creator info comes from: DLsite / FANZA (which first), and the fallbacks */
export function MetaSettings() {
  const { settings: s, updateSettings } = useApp()
  if (!s) return null
  const toggleSource = (src: string) => {
    const has = s.metaSources.includes(src)
    const next = has ? s.metaSources.filter((x) => x !== src) : [...s.metaSources, src]
    updateSettings({ metaSources: next })
  }
  const moveSource = (src: string) => {
    const rest = s.metaSources.filter((x) => x !== src)
    updateSettings({ metaSources: [src, ...rest] })
  }
  return (
    <section id="set-meta">
      <h3>{t('settings.metaSources')}</h3>
      <p className="muted small">{t('settings.metaSourcesHint')}</p>
      {['dlsite', 'fanza'].map((src) => (
        <label key={src} className="row-setting">
          <span>
            {src === 'dlsite' ? t('settings.dlsite') : t('settings.fanza')}
            {s.metaSources[0] === src && <small className="muted">{t('settings.preferred')}</small>}
          </span>
          <span className="inline">
            {s.metaSources.includes(src) && s.metaSources[0] !== src && (
              <button className="btn ghost small" onClick={() => moveSource(src)}>
                {t('settings.makePreferred')}
              </button>
            )}
            <input type="checkbox" checked={s.metaSources.includes(src)} onChange={() => toggleSource(src)} />
          </span>
        </label>
      ))}
      <h3>{t('settings.fallback')}</h3>
      <p className="muted small">{t('settings.fallbackHint')}</p>
      {[
        ['pawchive', 'pawchive', t('settings.pawchiveHint')],
        ['duckduckgo', 'DuckDuckGo', t('settings.duckduckgoHint')]
      ].map(([src, label, hint]) => (
        <label key={src} className="row-setting">
          <span>
            {label}
            {hint && <small className="muted">{hint}</small>}
          </span>
          <input
            type="checkbox"
            checked={(s.fallbackSources ?? []).includes(src)}
            onChange={() => {
              const cur = s.fallbackSources ?? []
              updateSettings({ fallbackSources: cur.includes(src) ? cur.filter((x) => x !== src) : [...cur, src] })
            }}
          />
        </label>
      ))}
    </section>
  )
}
