import { t } from '../../i18n'
import { useApp } from '../../state'
import type { ViewerSettings } from '../../types'
import { PredecodeSetting } from '../PredecodeSetting'
import { SlideCurveSetting } from '../SlideCurveSetting'

/** The viewer: how works open, the pictures' quality, and how it moves (decoding ahead, the slideshow's pace) */
export function ViewerSettingsSection() {
  const { settings: s, updateSettings } = useApp()
  if (!s) return null
  return (
    <section id="set-viewer">
      <h3>{t('settings.viewer')}</h3>
      <h4>{t('settings.viewerOpen')}</h4>
      <label className="row-setting">
        <span>
          {t('settings.autoFullscreen')}
          <small className="muted">{t('settings.autoFullscreenHint')}</small>
        </span>
        <input
          type="checkbox"
          checked={s.viewer.autoFullscreen ?? false}
          onChange={(e) => updateSettings({ viewer: { autoFullscreen: e.target.checked } as ViewerSettings })}
        />
      </label>
      <label className="row-setting">
        <span>
          {t('settings.spreadForManga')}
          <small className="muted">{t('settings.spreadForMangaHint')}</small>
        </span>
        <input
          type="checkbox"
          checked={s.viewer.spreadForManga ?? false}
          onChange={(e) => updateSettings({ viewer: { spreadForManga: e.target.checked } as ViewerSettings })}
        />
      </label>
      <h4>{t('settings.viewerQuality')}</h4>
      <label className="row-setting">
        <span>
          {t('settings.moire')}
          <small className="muted">{t('settings.moireHint')}</small>
        </span>
        <select value={s.viewer.moire ?? ''} onChange={(e) => updateSettings({ viewer: { moire: e.target.value } as ViewerSettings })}>
          <option value="">{t('settings.moireOff')}</option>
          <option value="weak">{t('settings.moireWeak')}</option>
          <option value="strong">{t('settings.moireStrong')}</option>
        </select>
      </label>
      <label className="row-setting">
        <span>
          {t('settings.sharpen')}
          <small className="muted">{t('settings.sharpenHint')}</small>
        </span>
        <select value={s.viewer.sharpen ?? ''} onChange={(e) => updateSettings({ viewer: { sharpen: e.target.value } as ViewerSettings })}>
          <option value="">{t('settings.moireOff')}</option>
          <option value="weak">{t('settings.moireWeak')}</option>
          <option value="strong">{t('settings.moireStrong')}</option>
        </select>
      </label>
      <h4>{t('settings.viewerMotion')}</h4>
      <PredecodeSetting />
      <SlideCurveSetting />
    </section>
  )
}
