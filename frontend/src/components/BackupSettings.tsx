import { useEffect, useState } from 'react'
import { api } from '../api'
import { errorText, t } from '../i18n'
import { useApp } from '../state'
import type { BackupInfo } from '../types'
import { Modal } from './Modal'

/**
 * Backups in the settings: when they are made by themselves (never, at each start, every n days), how many are kept,
 * whether the plugins' secret settings go in, making one now, and putting one back (from the list or a file)
 */
export function BackupSettings() {
  const { settings, updateSettings, toast } = useApp()
  const [list, setList] = useState<BackupInfo[]>([])
  const reload = () => void api.backups().then(setList)
  useEffect(reload, [])
  // the backup being put back, while asking whether it replaces what is here
  const [restoring, setRestoring] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  if (!settings) return null
  const backupNow = async () => {
    setBusy(true)
    try {
      await api.backupNow()
      toast(t('backup.made'))
      reload()
    } catch (e) {
      toast(errorText(e))
    } finally {
      setBusy(false)
    }
  }
  const chooseFile = async () => {
    const path = await api.chooseBackup(t('backup.chooseTitle')).catch(() => '')
    if (path) setRestoring(path)
  }
  const restore = async (replace: boolean) => {
    if (!restoring) return
    setBusy(true)
    try {
      await api.restoreBackup(restoring, replace)
      // the screens read everything again
      window.location.reload()
    } catch (e) {
      toast(errorText(e))
      setBusy(false)
      setRestoring(null)
    }
  }
  return (
    <section id="set-backup">
      <h3>{t('backup.title')}</h3>
      <div className="row-setting">
        <span>
          {t('backup.auto')}
          <small className="muted">{t('backup.autoHint')}</small>
        </span>
        <span className="backup-auto">
          <select
            value={settings.backupAuto ?? ''}
            onChange={(e) => updateSettings({ backupAuto: e.target.value as '' | 'start' | 'days' })}
          >
            <option value="">{t('backup.autoOff')}</option>
            <option value="start">{t('backup.autoStart')}</option>
            <option value="days">{t('backup.autoDays')}</option>
          </select>
          {settings.backupAuto === 'days' && (
            <>
              <input
                inputMode="numeric"
                value={settings.backupDays ?? 7}
                onChange={(e) => Number(e.target.value) >= 1 && updateSettings({ backupDays: Math.floor(Number(e.target.value)) })}
              />
              {t('backup.daysUnit')}
            </>
          )}
        </span>
      </div>
      <label className="row-setting">
        <span>
          {t('backup.keep')}
          <small className="muted">{t('backup.keepHint')}</small>
        </span>
        <input
          className="backup-keep"
          inputMode="numeric"
          value={settings.backupKeep ?? 5}
          onChange={(e) => Number(e.target.value) >= 1 && updateSettings({ backupKeep: Math.floor(Number(e.target.value)) })}
        />
      </label>
      <label className="row-setting">
        <span>
          {t('backup.secrets')}
          <small className="muted">{t('backup.secretsHint')}</small>
        </span>
        <input type="checkbox" checked={!!settings.backupSecrets} onChange={(e) => updateSettings({ backupSecrets: e.target.checked })} />
      </label>
      <div className="row-setting">
        <span>{t('backup.actions')}</span>
        <span className="backup-buttons">
          <button className="btn" disabled={busy} onClick={() => void backupNow()}>
            {t('backup.now')}
          </button>
          <button className="btn local-only" onClick={() => void api.openBackupFolder()}>
            {t('backup.openFolder')}
          </button>
          <button className="btn local-only" disabled={busy} onClick={() => void chooseFile()}>
            {t('backup.fromFile')}
          </button>
        </span>
      </div>
      {list.length > 0 && (
        <ul className="backup-list">
          {list.map((b) => (
            <li key={b.path}>
              <span>{new Date(b.at).toLocaleString()}</span>
              <span className="muted">{(b.size / 1024).toFixed(0)} KB</span>
              <button className="btn small local-only" disabled={busy} onClick={() => setRestoring(b.path)}>
                {t('backup.restore')}
              </button>
            </li>
          ))}
        </ul>
      )}
      {restoring && (
        <Modal
          title={t('backup.restoreTitle')}
          onClose={() => !busy && setRestoring(null)}
          footer={
            <>
              <button className="btn ghost" disabled={busy} onClick={() => setRestoring(null)}>
                {t('common.cancel')}
              </button>
              <div className="spacer" />
              <button className="btn" disabled={busy} onClick={() => void restore(false)}>
                {t('backup.add')}
              </button>
              <button className="btn primary" disabled={busy} onClick={() => void restore(true)}>
                {t('backup.replace')}
              </button>
            </>
          }
        >
          <p>{t('backup.restoreHint')}</p>
          <code className="muted small">{restoring}</code>
        </Modal>
      )}
    </section>
  )
}
