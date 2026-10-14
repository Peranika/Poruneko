import { t } from '../../i18n'
import { useApp } from '../../state'
import type { Settings } from '../../types'
import { FileNameFormat } from '../FileNameFormat'

/** Downloads: when, how many at once, file names, temporary files, files of works unbookmarked, page range thumbnails */
export function DownloadSettings() {
  const { settings: s, updateSettings } = useApp()
  if (!s) return null
  return (
    <section id="set-downloads">
      <h3>{t('settings.downloads')}</h3>
      <label className="row-setting">
        <span>{t('settings.autoDownload')}</span>
        <input type="checkbox" checked={s.autoDownload} onChange={(e) => updateSettings({ autoDownload: e.target.checked })} />
      </label>
      <label className="row-setting">
        <span>{t('settings.concurrency')}</span>
        <input
          type="number"
          min={1}
          max={8}
          value={s.downloadConcurrency}
          onChange={(e) => updateSettings({ downloadConcurrency: Math.min(8, Math.max(1, Number(e.target.value) || 1)) })}
        />
      </label>
      <FileNameFormat />
      <label className="row-setting">
        <span>
          {t('settings.tempFiles')}
          <small className="muted">{t('settings.tempFilesHint')}</small>
        </span>
        <select value={s.tempFiles ?? 'startup'} onChange={(e) => updateSettings({ tempFiles: e.target.value as Settings['tempFiles'] })}>
          <option value="startup">{t('settings.tempFilesStartup')}</option>
          <option value="viewerClose">{t('settings.tempFilesViewerClose')}</option>
          <option value="pack">{t('settings.tempFilesPack')}</option>
        </select>
      </label>
      <label className="row-setting">
        <span>{t('settings.deleteOnUnbookmark')}</span>
        <input
          type="checkbox"
          checked={s.deleteFilesOnUnbookmark}
          onChange={(e) => updateSettings({ deleteFilesOnUnbookmark: e.target.checked })}
        />
      </label>
      <label className="row-setting">
        <span>
          {t('settings.rangeThumb')}
          <small className="muted">{t('settings.rangeThumbHint')}</small>
        </span>
        <select value={s.rangeThumb ?? 'page'} onChange={(e) => updateSettings({ rangeThumb: e.target.value as 'page' | 'source' })}>
          <option value="page">{t('settings.rangeThumbPage')}</option>
          <option value="source">{t('settings.rangeThumbSource')}</option>
        </select>
      </label>
    </section>
  )
}
