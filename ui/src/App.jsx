import { useCallback, useEffect, useState } from 'react'
import { getKey, setKey } from './api.js'
import SignIn from './pages/SignIn.jsx'
import Projects from './pages/Projects.jsx'
import Project from './pages/Project.jsx'
import Settings from './pages/Settings.jsx'
import Health from './pages/Health.jsx'
import Setup from './pages/Setup.jsx'
import Scripts from './pages/Scripts.jsx'
import Button from './components/Button.jsx'

// Addresses live after the #, so the server only ever serves one page.
const read = () => window.location.hash.replace(/^#\/?/, '').split('/').filter(Boolean)

export default function App() {
  const [signedIn, setSignedIn] = useState(() => !!getKey())
  const [route, setRoute] = useState(read)
  const [theme, setTheme] = useState(() => localStorage.getItem('sethu-theme') || 'dark')

  useEffect(() => {
    const changed = () => setRoute(read())
    window.addEventListener('hashchange', changed)
    return () => window.removeEventListener('hashchange', changed)
  }, [])
  useEffect(() => {
    document.documentElement.dataset.theme = theme
    localStorage.setItem('sethu-theme', theme)
  }, [theme])

  const signOut = useCallback(() => { setKey(''); setSignedIn(false) }, [])
  // Any page that is refused sends the owner back to sign in.
  const failed = useCallback(error => {
    if (error.status === 401) { signOut(); return '' }
    return error.message
  }, [signOut])

  if (!signedIn) return <SignIn onSignedIn={() => setSignedIn(true)} />

  const [section, name, tab, sub, view] = route
  const at = ['settings', 'health', 'setup', 'scripts'].includes(section) ? section : 'projects'
  return <>
    <header className="bar">
      <a className="brand" href="#/">Sethu</a>
      <nav aria-label="Main">
        <a href="#/" aria-current={at === 'projects' ? 'page' : undefined}>Projects</a>
        <a href="#/scripts" aria-current={at === 'scripts' ? 'page' : undefined}>Scripts</a>
        <a href="#/setup" aria-current={at === 'setup' ? 'page' : undefined}>Setup</a>
        <a href="#/health" aria-current={at === 'health' ? 'page' : undefined}>Health</a>
        <a href="#/settings" aria-current={at === 'settings' ? 'page' : undefined}>Settings</a>
      </nav>
      <Button variant="text" onClick={() => setTheme(theme === 'dark' ? 'light' : 'dark')}>{theme === 'dark' ? 'Light' : 'Dark'}</Button>
      <Button variant="text" onClick={signOut}>Sign out</Button>
    </header>
    <main>
      {at === 'scripts' ? <Scripts failed={failed} />
        : at === 'setup' ? <Setup failed={failed} />
        : at === 'settings' ? <Settings failed={failed} />
        : at === 'health' ? <Health failed={failed} />
          : section === 'projects' && name ? <Project key={name} name={name} tab={tab || 'activity'} sub={sub || ''} view={view || ''} failed={failed} />
            : <Projects failed={failed} />}
    </main>
  </>
}
