import { t } from '../../i18n'
import { GestureSettings } from '../GestureSettings'
import { KeybindingSettings } from '../KeybindingSettings'

/** Controls: the keys and the gamepad (a keyboard or a pad can be used with a tablet too) and the gestures (on a touch screen) */
export function ControlSettings() {
  return (
    <section id="set-controls">
      <h3>{t('settings.controls')}</h3>
      <h4>{t('settings.keys')}</h4>
      <KeybindingSettings />
      <GestureSettings />
    </section>
  )
}
