import { t } from '../../i18n'
import { useApp } from '../../state'
import type { Settings, SiteInfo } from '../../types'

/** Lists: how the sites' screens show in the sidebar, reading the next page on, the info the Favorites feed keeps */
export function ListSettings({ sites }: { sites: SiteInfo[] }) {
  const { settings: s, updateSettings } = useApp()
  if (!s) return null
  return (
    <section id="set-lists">
      <h3>{t('settings.browse')}</h3>
      <label className="row-setting">
        <span>
          {t('settings.siteScreens')}
          <small className="muted">{t('settings.siteScreensHint')}</small>
        </span>
        <select value={s.siteScreens ?? ''} onChange={(e) => updateSettings({ siteScreens: e.target.value as Settings['siteScreens'] })}>
          <option value="">{t('settings.siteScreensList')}</option>
          <option value="grid">{t('settings.siteScreensGrid')}</option>
        </select>
      </label>
      <label className="row-setting">
        <span>
          {t('settings.siteScreensOpen')}
          <small className="muted">{t('settings.siteScreensOpenHint')}</small>
        </span>
        <input type="checkbox" checked={!!s.siteScreensOpen} onChange={(e) => updateSettings({ siteScreensOpen: e.target.checked })} />
      </label>
      <label className="row-setting">
        <span>
          {t('settings.infiniteScroll')}
          <small className="muted">{t('settings.infiniteScrollHint')}</small>
        </span>
        <input type="checkbox" checked={s.infiniteScroll} onChange={(e) => updateSettings({ infiniteScroll: e.target.checked })} />
      </label>
      {sites.some((x) => x.feed) && (
        <label className="row-setting">
          <span>
            {t('settings.feedInfoMB')}
            <small className="muted">{t('settings.feedInfoMBHint')}</small>
          </span>
          <select value={s.feedInfoMB || 50} onChange={(e) => updateSettings({ feedInfoMB: Number(e.target.value) })}>
            {[20, 50, 100, 200, 500].map((mb) => (
              <option key={mb} value={mb}>
                {mb} MB
              </option>
            ))}
          </select>
        </label>
      )}
    </section>
  )
}
