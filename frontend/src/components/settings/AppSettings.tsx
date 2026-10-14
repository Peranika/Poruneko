import { useEffect, useState } from 'react'
import { api } from '../../api'
import { isRemote } from '../../backend'
import { errorText, t } from '../../i18n'
import { useApp } from '../../state'
import { AndroidConnect } from '../AndroidConnect'
import { BackupSettings } from '../BackupSettings'
import { RemoteSettings } from '../RemoteSettings'

/** How long a restarting app may take to come back before the page reloads anyway (ms) */
const HOST_RESTART_LIMIT = 60_000

/**
 * Waits for the app on the computer to restart: until it answers with another start time than before (it may be
 * gone for less than a second, or a while). false when it still is the same instance after the limit
 */
async function waitForHost(before: number): Promise<boolean> {
  const start = Date.now()
  while (Date.now() - start < HOST_RESTART_LIMIT) {
    await new Promise((r) => setTimeout(r, 700))
    // no answer: it is still restarting
    const now = await api.startedAt().catch(() => before)
    if (now !== before) return true
  }
  return false
}

/** Restarting the app on the computer (a browser of remote access only); the page reloads once it is back */
function HostRestart() {
  const { toast } = useApp()
  const [waiting, setWaiting] = useState(false)
  const restart = async () => {
    if (!confirm(t('settings.hostRestartConfirm'))) return
    let before: number
    try {
      before = await api.startedAt()
      await api.restartHost()
    } catch (e) {
      toast(errorText(e))
      return
    }
    setWaiting(true)
    if (await waitForHost(before)) {
      location.reload()
      return
    }
    // the app went on running: it did not restart (its log on the computer tells why)
    setWaiting(false)
    toast(t('settings.hostRestartFailed'))
  }
  return (
    <div className="row-setting">
      <span>
        {t('settings.hostRestart')}
        <small className="muted">{waiting ? t('settings.hostRestarting') : t('settings.hostRestartHint')}</small>
      </span>
      <button className="btn" disabled={waiting} onClick={() => void restart()}>
        {t('settings.restart')}
      </button>
    </div>
  )
}

/** Connection and the app: remote access and Android, backups, the version and updates, the window */
export function AppSettings() {
  const { settings: s, updateSettings, checkUpdate } = useApp()
  const [version, setVersion] = useState('')
  useEffect(() => void api.appVersion().then(setVersion), [])
  if (!s) return null
  return (
    <section id="set-app">
      <h3>{t('settings.app')}</h3>
      <RemoteSettings />
      <AndroidConnect />
      <BackupSettings />
      <section id="set-update">
        <h4>{t('update.title')}</h4>
        <div className="row-setting">
          <span>
            {t('update.version', { version })}
            <small className="muted">{t('update.checkHint')}</small>
          </span>
          <button className="btn" onClick={() => void checkUpdate(true)}>
            {t('update.checkNow')}
          </button>
        </div>
        <label className="row-setting">
          <span>{t('update.checkAtStart')}</span>
          <input
            type="checkbox"
            checked={s.updateCheck !== 'off'}
            onChange={(e) => updateSettings({ updateCheck: e.target.checked ? '' : 'off' })}
          />
        </label>
        {isRemote() && <HostRestart />}
      </section>
      <section id="set-window" className="local-only">
        <h4>{t('settings.window')}</h4>
        <label className="row-setting">
          <span>
            {t('settings.rememberWindow')}
            <small className="muted">{t('settings.rememberWindowHint')}</small>
          </span>
          <input type="checkbox" checked={s.rememberWindow} onChange={(e) => updateSettings({ rememberWindow: e.target.checked })} />
        </label>
        <label className="row-setting">
          <span>
            {t('settings.rememberScreen')}
            <small className="muted">{t('settings.rememberScreenHint')}</small>
          </span>
          <input type="checkbox" checked={s.rememberScreen} onChange={(e) => updateSettings({ rememberScreen: e.target.checked })} />
        </label>
      </section>
    </section>
  )
}
