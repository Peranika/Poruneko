import { useEffect, useState } from 'react'
import { api } from '../../api'
import { errorText, t } from '../../i18n'
import { creatorLabel, loadMoreOf, specFilters, textOf } from '../../browseSpec'
import { useApp } from '../../state'
import type { FilterSpec, LoadMore, NGCreator, PluginInfo, SiteInfo } from '../../types'
import { FileNameFormat } from '../FileNameFormat'
import { Icon } from '../Icon'
import { ImageIcon } from '../TabIcon'

/** The plugins loaded at startup (they are added here, or by putting .wasm files in a plugins folder) */
export function PluginList({ list }: { list: PluginInfo[] | null }) {
  const { toast } = useApp()
  // the plugins added since the start (loaded once the app starts again)
  const [added, setAdded] = useState<PluginInfo[]>([])
  const add = async () => {
    try {
      const p = await api.addPlugin(t('settings.addPluginTitle'))
      if (p) setAdded((xs) => [...xs.filter((x) => x.id !== p.id), p])
    } catch (e) {
      toast(errorText(e))
    }
  }
  return (
    <section id="set-plugins">
      <h3>{t('settings.plugins')}</h3>
      <div className="row-setting local-only">
        <span>
          {t('settings.addPlugin')}
          <small className="muted">{t('settings.addPluginHint')}</small>
        </span>
        <button className="btn" onClick={() => void add()}>
          {t('settings.addPluginButton')}
        </button>
      </div>
      {added.length > 0 && (
        <div className="row-setting local-only">
          <span>{t('settings.pluginsAdded', { names: added.map((p) => `${p.name} ${p.version}`).join(', ') })}</span>
          <button className="btn" onClick={() => void api.restartApp().catch((e) => toast(errorText(e)))}>
            {t('settings.restart')}
          </button>
        </div>
      )}
      <div className="row-setting">
        <span>
          {list && list.length > 0 ? (
            list.map((p) => (
              <span key={p.id} className="plugin-row" title={p.file}>
                {p.name} <small className="muted">{pluginDetail(p)}</small>
              </span>
            ))
          ) : (
            <span className="muted">{t('settings.noPlugins')}</span>
          )}
          <small className="muted">{t('settings.pluginsHint')}</small>
        </span>
      </div>
    </section>
  )
}

/** The paces a site's Favorites feed can be checked at (see FeedSiteSettings.pace) */
const FEED_PACES = ['', 'low', 'high', 'every:6h', 'every:12h', 'every:24h', 'every:168h'] as const

/** How often a site's Favorites feed is checked: on its own or only while Favorites is open, and at what pace */
function FeedSettings({ site }: { site: string }) {
  const { settings, updateSettings } = useApp()
  const own = settings?.feed?.[site] ?? {}
  const set = (p: { off?: boolean; pace?: string }) => updateSettings({ feed: { ...settings?.feed, [site]: { ...own, ...p } } })
  return (
    <>
      <label className="row-setting">
        <span>
          {t('settings.feedAuto')}
          <small className="muted">{t('settings.feedAutoHint')}</small>
        </span>
        <input type="checkbox" checked={!own.off} onChange={(e) => set({ off: !e.target.checked })} />
      </label>
      <label className="row-setting">
        <span>
          {t('settings.feedPace')}
          <small className="muted">{t('settings.feedPaceHint')}</small>
        </span>
        <select value={own.pace ?? ''} onChange={(e) => set({ pace: e.target.value })}>
          {FEED_PACES.map((p) => (
            <option key={p} value={p}>
              {t(`settings.feedPaces.${p}`)}
            </option>
          ))}
        </select>
      </label>
    </>
  )
}

/** A plugin's version and hosts (or a Susie plug-in's formats) */
const pluginDetail = (p: PluginInfo): string =>
  p.kind === 'susie'
    ? t('settings.pluginFormats', { formats: p.formats.join(' ') })
    : `${p.version} — ${t('settings.pluginHosts', { hosts: (p.displayHosts?.length ? p.displayHosts : p.hosts).join(', ') })}`

/**
 * Everything about one site, in one section: its plugin, where its works are saved, their file names, when its lists
 * load the next page, the plugin's own settings and the values its filters start with
 */
export function SiteSection({ site, plugin, onDirChanged }: { site: SiteInfo; plugin?: PluginInfo; onDirChanged(): void }) {
  const { settings, updateSettings, refreshSettings, toast } = useApp()
  const values = settings?.pluginSettings?.[site.id] ?? {}
  const setValue = (id: string, value: string) => {
    const all = settings?.pluginSettings ?? {}
    updateSettings({ pluginSettings: { ...all, [site.id]: { ...all[site.id], [id]: value } } })
  }
  const chooseDir = async () => {
    try {
      if (!(await api.chooseSiteDir(site.id, t('settings.siteDirDialog', { name: site.name })))) return
      toast(t('settings.libraryDirChanged'))
      onDirChanged()
      await refreshSettings()
    } catch (e) {
      toast(errorText(e))
    }
  }
  // the plugin's own settings first, then the values its filters start with (choosing one on the list screen sets
  // it too)
  const own = specFilters(site.browse, 'settings')
  const defaults = specFilters(site.browse, 'browse').filter((f) => !f.multi)
  // the creators whose works the site's lists leave out (put there from a work's page)
  const ng = settings?.ngCreators?.[site.id] ?? []
  const removeNG = (c: NGCreator) =>
    updateSettings({ ngCreators: { ...settings?.ngCreators, [site.id]: ng.filter((x) => !(x.ns === c.ns && x.name === c.name)) } })
  const [signingIn, setSigningIn] = useState(false)
  const login = async (fresh: boolean) => {
    setSigningIn(true)
    try {
      const got = await api.siteLogin(site.id, t('settings.loginTitle', { name: site.name }), fresh)
      if (!got) return
      const all = settings?.pluginSettings ?? {}
      updateSettings({ pluginSettings: { ...all, [site.id]: { ...all[site.id], ...got } } })
      toast(t('settings.loggedIn', { name: site.name }))
    } catch (e) {
      toast(errorText(e))
    } finally {
      setSigningIn(false)
    }
  }
  return (
    <section id={`set-site-${site.id}`}>
      <h3 className="settings-site-head">
        <span className="site-head-icon">{site.icon ? <ImageIcon url={site.icon} /> : <Icon name="globe" size={18} />}</span>
        {site.name}
        {plugin && <small className="muted">{pluginDetail(plugin)}</small>}
      </h3>
      {site.login && (
        <div className="row-setting local-only">
          <span>
            {t('settings.login')}
            <small className="muted">{t('settings.loginHint')}</small>
          </span>
          <div className="login-buttons">
            <button className="btn" disabled={signingIn} onClick={() => void login(false)}>
              {t('settings.loginOpen')}
            </button>
            <button className="btn" disabled={signingIn} onClick={() => void login(true)}>
              {t('settings.loginOther')}
            </button>
          </div>
        </div>
      )}
      {own.map((f) => (
        <label key={f.id} className="row-setting">
          <span>
            {textOf(f.label)}
            {f.hint && <small className="muted">{textOf(f.hint)}</small>}
          </span>
          <PluginValue f={f} value={values[f.id] ?? f.default ?? ''} onChange={(v) => setValue(f.id, v)} />
        </label>
      ))}
      <div className="row-setting">
        <span>
          {t('settings.siteDir')}
          <small className="muted">{t('settings.libraryDirHint')}</small>
        </span>
        <div className="path-pick">
          <code title={site.dir}>{site.dir}</code>
          <button className="btn local-only" onClick={() => void chooseDir()}>
            {t('settings.change')}
          </button>
        </div>
      </div>
      {ng.length > 0 && (
        <div className="row-setting">
          <span>
            {t('settings.ngCreators')}
            <small className="muted">{t('settings.ngCreatorsHint')}</small>
          </span>
          <div className="ng-list">
            {ng.map((c) => (
              <span key={c.ns + ':' + c.name} className="chip">
                <span className="muted small">
                  {c.ns === 'group'
                    ? creatorLabel('group', site.id, t('common.circle'))
                    : creatorLabel('artist', site.id, t('common.artist'))}
                </span>{' '}
                {c.name}
                <button className="icon-btn small" title={t('gallery.ngRemove')} onClick={() => removeNG(c)}>
                  <Icon name="close" size={12} />
                </button>
              </span>
            ))}
          </div>
        </div>
      )}
      <FileNameFormat site={site} />
      {settings?.infiniteScroll && (
        <label className="row-setting">
          <span>
            {t('settings.loadMore')}
            <small className="muted">{t('settings.loadMoreHint')}</small>
          </span>
          <select
            value={loadMoreOf(site.id, settings.siteLoadMore)}
            onChange={(e) => updateSettings({ siteLoadMore: { ...settings.siteLoadMore, [site.id]: e.target.value as LoadMore } })}
          >
            <option value="near">{t('settings.loadMoreNear')}</option>
            <option value="bottom">{t('settings.loadMoreBottom')}</option>
            <option value="button">{t('settings.loadMoreButton')}</option>
          </select>
        </label>
      )}
      {site.feed && settings && <FeedSettings site={site.id} />}
      {defaults.map((f) => (
        <label key={f.id} className="row-setting">
          <span>
            {t('settings.pluginDefault', { filter: textOf(f.label) })}
            <small className="muted">{t('settings.pluginDefaultHint')}</small>
          </span>
          <PluginValue f={f} value={values[f.id] ?? f.default ?? ''} onChange={(v) => setValue(f.id, v)} />
        </label>
      ))}
    </section>
  )
}

/** The value of a plugin's setting or filter: a line of text, or a choice of its options */
function PluginValue({ f, value, onChange }: { f: FilterSpec; value: string; onChange(v: string): void }) {
  if (f.kind === 'text' || f.kind === 'secret') return <PluginTextSetting value={value} secret={f.kind === 'secret'} onChange={onChange} />
  return (
    <select value={value} onChange={(e) => onChange(e.target.value)}>
      {f.options.map((o) => (
        <option key={o.value} value={o.value}>
          {textOf(o.label)}
        </option>
      ))}
    </select>
  )
}

/** A plugin's setting that is a line of text (saved when the field is left; a secret one is shown hidden) */
function PluginTextSetting({ value, secret, onChange }: { value: string; secret: boolean; onChange(v: string): void }) {
  const [v, setV] = useState(value)
  const [shown, setShown] = useState(false)
  useEffect(() => setV(value), [value])
  const commit = () => v.trim() !== value && onChange(v.trim())
  return (
    <span className="plugin-text">
      <input
        type={secret && !shown ? 'password' : 'text'}
        value={v}
        spellCheck={false}
        autoComplete="off"
        onChange={(e) => setV(e.target.value)}
        onBlur={commit}
        onKeyDown={(e) => e.key === 'Enter' && commit()}
      />
      {secret && (
        <button
          type="button"
          className="icon-btn small"
          title={shown ? t('settings.hideSecret') : t('settings.showSecret')}
          onClick={() => setShown(!shown)}
        >
          <Icon name="eye" size={14} />
        </button>
      )}
    </span>
  )
}
