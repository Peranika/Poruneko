import { t } from '../../i18n'
import { GestureSettings } from '../GestureSettings'
import { KeybindingSettings } from '../KeybindingSettings'

/** Controls: the keys (on a PC) and the gestures (on a touch screen) */
export function ControlSettings() {
  return (
    <section id="set-controls">
      <h3>{t('settings.controls')}</h3>
      <div className="local-only">
        <h4>{t('settings.keys')}</h4>
        <KeybindingSettings />
      </div>
      <GestureSettings />
    </section>
  )
}
