import { createRoot } from 'react-dom/client'
import { api } from './api'
import { androidPage, go as Go, isWails } from './backend'
import { applyFontScale, applyTheme } from './display'
import { resolveLanguage, setLanguage } from './i18n'
import '@fontsource-variable/noto-sans-jp'
import '@fontsource-variable/noto-sans-mono'
import './style.css'

// decide the UI language before loading the UI modules (some keep text as constants)
async function start() {
  const lang = await Go.UILanguage().catch(() => '')
  // the styles differ in a browser of remote access (outside Wails)
  const remote = !isWails()
  if (remote) document.documentElement.dataset.remote = ''
  // in the Android app (its own back button goes back)
  if (androidPage()) document.documentElement.dataset.androidApp = ''
  const settings = await api.getSettings().catch(() => null)
  // the backend decides the language (the setting, or the OS display language) so both sides agree; a browser of
  // remote access goes by its own language when the device has no setting
  setLanguage(resolveLanguage(settings?.uiLanguage || (remote ? navigator.language.slice(0, 2) : lang)))
  applyFontScale(settings?.fontScale)
  applyTheme(settings?.theme, settings?.accent)
  // Japanese names of the site's tags (from a site plugin; none without one). labels keeps text as constants,
  // so it is loaded only now that the language is set
  const [{ setTagNamesJa }, tagNames] = await Promise.all([import('./labels'), Go.TagNamesJa().catch(() => ({}))])
  setTagNamesJa(tagNames)
  const [{ default: App }, { AppProvider }, { startReads }] = await Promise.all([import('./App'), import('./state'), import('./reads')])
  // how far works were read, there before a work is opened (to open it where it was left)
  await startReads()
  // the marks put in works (on their pages and in the viewer)
  void import('./marks').then((m) => m.startMarks())
  // the new works of each site's Favorites feed (on its tab)
  void import('./feed').then((m) => m.startFeed())
  createRoot(document.getElementById('root')!).render(
    <AppProvider>
      <App />
    </AppProvider>
  )
}

void start()
