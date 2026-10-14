import { api } from '../../api'
import { ACCENT_PRESETS, DEFAULT_ACCENT, FONT_SCALES } from '../../display'
import { t } from '../../i18n'
import { useApp } from '../../state'
import type { Settings } from '../../types'

/** Accent color: a few presets, and any color through the color picker at the end */
function AccentPicker({ value, onChange }: { value: string; onChange(v: string): void }) {
  const custom = !ACCENT_PRESETS.includes(value.toLowerCase())
  return (
    <span className="accent-picker">
      {ACCENT_PRESETS.map((c) => (
        <button
          key={c}
          className={`accent-swatch ${value.toLowerCase() === c ? 'on' : ''}`}
          style={{ background: c }}
          title={c === DEFAULT_ACCENT ? t('settings.accentDefault') : c}
          onClick={() => onChange(c)}
        />
      ))}
      <label
        className={`accent-swatch custom ${custom ? 'on' : ''}`}
        title={t('settings.accentCustom')}
        style={custom ? { background: value } : undefined}
      >
        <input type="color" value={value} onChange={(e) => onChange(e.target.value)} />
      </label>
    </span>
  )
}

/** Display: the UI language, the size of text, the theme and the accent color */
export function DisplaySettings() {
  const { settings: s, updateSettings } = useApp()
  if (!s) return null
  // after changing the UI language, save and then reload the UI (some modules keep text as constants)
  const setUILanguage = (uiLanguage: Settings['uiLanguage']) => {
    void api.setSettings({ ...s, uiLanguage }).then(() => location.reload())
  }
  return (
    <section id="set-display">
      <h3>{t('settings.general')}</h3>
      <label className="row-setting">
        <span>
          {t('settings.uiLanguage')}
          <small className="muted">{t('settings.uiLanguageHint')}</small>
        </span>
        <select value={s.uiLanguage ?? ''} onChange={(e) => setUILanguage(e.target.value as Settings['uiLanguage'])}>
          <option value="">{t('settings.uiLanguageAuto')}</option>
          <option value="ja">日本語</option>
          <option value="en">English</option>
        </select>
      </label>
      <label className="row-setting">
        <span>{t('settings.fontScale')}</span>
        <select value={s.fontScale || 100} onChange={(e) => updateSettings({ fontScale: Number(e.target.value) })}>
          {FONT_SCALES.map((p) => (
            <option key={p} value={p}>
              {p === 100 ? t('settings.fontScaleNormal', { p }) : `${p}%`}
            </option>
          ))}
        </select>
      </label>
      <label className="row-setting">
        <span>{t('settings.theme')}</span>
        <select value={s.theme ?? ''} onChange={(e) => updateSettings({ theme: e.target.value as Settings['theme'] })}>
          <option value="">{t('settings.themeDark')}</option>
          <option value="light">{t('settings.themeLight')}</option>
          <option value="system">{t('settings.themeSystem')}</option>
        </select>
      </label>
      <div className="row-setting">
        <span>{t('settings.accent')}</span>
        <AccentPicker
          value={s.accent || DEFAULT_ACCENT}
          onChange={(accent) => updateSettings({ accent: accent === DEFAULT_ACCENT ? '' : accent })}
        />
      </div>
    </section>
  )
}
