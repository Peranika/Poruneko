import { useState } from 'react'
import { api } from '../../api'
import { errorText, t } from '../../i18n'
import { useApp } from '../../state'
import type { LocalDir } from '../../types'
import { Icon } from '../Icon'
import { ImageIcon, TAB_ICONS, TabIcon } from '../TabIcon'

/** The local folders, each a tab: add with a dialog, change the tab's name and icon, reorder, remove with their works */
export function LocalDirs() {
  const { settings, refreshSettings, localIcons, reloadLocalIcons, toast } = useApp()
  const dirs = settings?.localDirs ?? []
  // the folder whose icon picker is open
  const [picking, setPicking] = useState<number | null>(null)
  const run = async (fn: () => Promise<unknown>) => {
    try {
      await fn()
    } catch (e) {
      toast(errorText(e))
    }
    await refreshSettings()
  }
  const add = () =>
    run(async () => {
      if (await api.addLocalDir(t('settings.localDirsDialog'))) toast(t('settings.localDirAdded'))
    })
  const remove = (d: LocalDir) => {
    if (!confirm(t('settings.localDirRemoveConfirm', { name: d.name }))) return
    void run(async () => {
      await api.removeLocalDir(d.id)
      toast(t('settings.localDirRemoved'))
    })
  }
  const setIcon = (d: LocalDir, icon: string) => {
    setPicking(null)
    void run(() => api.setLocalDir(d.id, d.name, icon))
  }
  return (
    <section id="set-localDirs">
      <h3>{t('settings.localDirs')}</h3>
      <p className="muted small">{t('settings.localDirsHint')}</p>
      <ul className="local-dirs">
        {dirs.map((d, i) => (
          <li key={d.id}>
            <div className="local-dir-row">
              <button className="icon-btn" title={t('settings.localDirIcon')} onClick={() => setPicking(picking === d.id ? null : d.id)}>
                <TabIcon icon={d.icon} />
              </button>
              <input
                className="local-dir-name"
                defaultValue={d.name}
                key={d.name}
                title={t('settings.localDirName')}
                onBlur={(e) => e.target.value.trim() !== d.name && void run(() => api.setLocalDir(d.id, e.target.value, d.icon))}
                onKeyDown={(e) => e.key === 'Enter' && e.currentTarget.blur()}
              />
              <code title={d.path}>{d.path}</code>
              <button
                className="icon-btn small"
                disabled={i === 0}
                title={t('settings.localDirUp')}
                onClick={() => void run(() => api.moveLocalDir(d.id, -1))}
              >
                <Icon name="back" size={14} className="rot90" />
              </button>
              <button
                className="icon-btn small"
                disabled={i === dirs.length - 1}
                title={t('settings.localDirDown')}
                onClick={() => void run(() => api.moveLocalDir(d.id, 1))}
              >
                <Icon name="forward" size={14} className="rot90" />
              </button>
              <button className="btn ghost small" onClick={() => remove(d)}>
                {t('settings.localDirRemove')}
              </button>
            </div>
            {picking === d.id && (
              <div className="icon-picker">
                {TAB_ICONS.map((name) => (
                  <button key={name} className={d.icon === name ? 'on' : ''} onClick={() => setIcon(d, name)}>
                    <Icon name={name} size={20} />
                  </button>
                ))}
                {localIcons.map((f) => (
                  <button
                    key={f.name}
                    className={d.icon === 'file:' + f.name ? 'on' : ''}
                    title={f.name}
                    onClick={() => setIcon(d, 'file:' + f.name)}
                  >
                    <ImageIcon url={f.url} />
                  </button>
                ))}
                <span className="icon-picker-actions">
                  <button
                    className="btn ghost small local-only"
                    onClick={() => void api.openIconsFolder().catch((e) => toast(errorText(e)))}
                  >
                    <Icon name="folder" size={14} /> {t('settings.iconsFolder')}
                  </button>
                  <button className="btn ghost small" onClick={reloadLocalIcons} title={t('settings.iconsReloadTitle')}>
                    <Icon name="refresh" size={14} />
                  </button>
                </span>
              </div>
            )}
          </li>
        ))}
      </ul>
      <div className="local-dirs-actions">
        <button className="btn small local-only" onClick={() => void add()}>
          <Icon name="plus" size={14} /> {t('settings.localDirAdd')}
        </button>
        {/* the works taken out of the library come back at the next scan */}
        <button
          className="btn ghost small"
          title={t('settings.restoreRemovedTitle')}
          onClick={() => void run(async () => toast(t('library.added', { n: await api.restoreIgnoredArchives() })))}
        >
          {t('settings.restoreRemoved')}
        </button>
      </div>
    </section>
  )
}
