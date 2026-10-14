import { Fragment, useEffect, useRef, useState } from 'react'
import { api } from '../api'
import { t } from '../i18n'
import { useApp } from '../state'
import type { PluginInfo, SiteInfo } from '../types'
import { Icon } from './Icon'
import { ImageIcon } from './TabIcon'
import { AppSettings } from './settings/AppSettings'
import { ControlSettings } from './settings/ControlSettings'
import { DisplaySettings } from './settings/DisplaySettings'
import { DownloadSettings } from './settings/DownloadSettings'
import { ListSettings } from './settings/ListSettings'
import { LocalDirs } from './settings/LocalDirSettings'
import { MetaSettings } from './settings/MetaSettings'
import { PluginList, SiteSection } from './settings/SiteSettings'
import { ViewerSettingsSection } from './settings/ViewerSettingsSection'

/** The sections, in page order: the app's own, then the sites (the plugins and each site's settings, listed under it) */
const SECTIONS: [id: string, label: () => string][] = [
  ['display', () => t('settings.general')],
  ['lists', () => t('settings.browse')],
  ['viewer', () => t('settings.viewer')],
  ['controls', () => t('settings.controls')],
  ['localDirs', () => t('settings.localDirs')],
  ['downloads', () => t('settings.downloads')],
  ['meta', () => t('settings.metaSources')],
  ['plugins', () => t('settings.sites')],
  ['app', () => t('settings.app')]
]

/** The sections the contents mark while they are read (a section inside one is not one of them) */
const NAV = new Set<string>(SECTIONS.map(([id]) => id))

export function SettingsView() {
  const { settings } = useApp()
  const [sites, setSites] = useState<SiteInfo[]>([])
  const [plugins, setPlugins] = useState<PluginInfo[] | null>(null)
  const reloadSites = () => void api.sites().then(setSites)
  useEffect(() => {
    reloadSites()
    void api.plugins().then(setPlugins)
  }, [])
  // the contents: the section being read is marked, clicking one scrolls to it
  const scroller = useRef<HTMLDivElement>(null)
  const [currentSection, setCurrentSection] = useState('display')
  useEffect(() => {
    const el = scroller.current
    if (!el) return
    const onScroll = () => {
      let cur = 'display'
      const top = el.getBoundingClientRect().top
      for (const sec of el.querySelectorAll<HTMLElement>('section[id^="set-"]')) {
        if (NAV.has(sec.id.slice(4)) && sec.getBoundingClientRect().top - top <= 60) cur = sec.id.slice(4)
      }
      // at the very bottom the last sections cannot reach the top: mark the last one
      if (el.scrollTop + el.clientHeight >= el.scrollHeight - 4) {
        const all = [...el.querySelectorAll<HTMLElement>('section[id^="set-"]')].filter((x) => NAV.has(x.id.slice(4)))
        if (all.length) cur = all[all.length - 1].id.slice(4)
      }
      setCurrentSection(cur)
    }
    onScroll()
    el.addEventListener('scroll', onScroll, { passive: true })
    return () => el.removeEventListener('scroll', onScroll)
  }, [sites.length, settings !== null]) // eslint-disable-line react-hooks/exhaustive-deps
  for (const site of sites) NAV.add(`site-${site.id}`)
  const goTo = (id: string) => document.getElementById(`set-${id}`)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  if (!settings) return null

  return (
    <div className="view settings">
      <div className="scroll" ref={scroller}>
        <div className="settings-layout">
          <nav className="settings-nav">
            {SECTIONS.map(([id, label]) => (
              <Fragment key={id}>
                <button className={currentSection === id ? 'active' : ''} onClick={() => goTo(id)}>
                  {label()}
                </button>
                {/* each site's settings, under the sites */}
                {id === 'plugins' &&
                  sites.map((site) => (
                    <button
                      key={site.id}
                      className={`sub ${currentSection === `site-${site.id}` ? 'active' : ''}`}
                      onClick={() => goTo(`site-${site.id}`)}
                    >
                      <span className="site-head-icon">{site.icon ? <ImageIcon url={site.icon} /> : <Icon name="globe" size={16} />}</span>
                      {site.name}
                    </button>
                  ))}
              </Fragment>
            ))}
          </nav>
          <div className="settings-inner">
            <h2>{t('settings.title')}</h2>
            <DisplaySettings />
            <ListSettings sites={sites} />
            <ViewerSettingsSection />
            <ControlSettings />
            <LocalDirs />
            <DownloadSettings />
            <MetaSettings />
            <PluginList list={plugins} />
            {/* each site's settings, after the plugins */}
            {sites.map((site) => (
              <SiteSection key={site.id} site={site} plugin={plugins?.find((p) => p.id === site.id)} onDirChanged={reloadSites} />
            ))}
            <AppSettings />
          </div>
        </div>
      </div>
    </div>
  )
}
