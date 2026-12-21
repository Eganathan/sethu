import { useCallback, useEffect, useState } from 'react'
import { getKey, setKey } from './api.js'
import SignIn from './pages/SignIn.jsx'
import IconButton from './components/IconButton.jsx'
import { helpFor } from './help.js'
import Projects from './pages/Projects.jsx'
import Project from './pages/Project.jsx'
import Settings from './pages/Settings.jsx'
import Health from './pages/Health.jsx'
import Setup from './pages/Setup.jsx'
import Scripts from './pages/Scripts.jsx'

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
  // Setup lives under Settings in the bar.
  const tabbed = at === 'setup' ? 'settings' : at
  return <>
    <header className="bar">
      <a className="brand" href="#/">Sethu</a>
      <nav aria-label="Main">
        <a href="#/" aria-current={tabbed === 'projects' ? 'page' : undefined}>Projects</a>
        <a href="#/scripts" aria-current={tabbed === 'scripts' ? 'page' : undefined}>Scripts</a>
        <a href="#/health" aria-current={tabbed === 'health' ? 'page' : undefined}>Health</a>
        <a href="#/settings" aria-current={tabbed === 'settings' ? 'page' : undefined}>Settings</a>
      </nav>
      <div className="bar-icons">
        <IconButton icon="help" label="Help for this screen (opens the guide)" href={helpFor(route)} />
        <IconButton icon={theme === 'dark' ? 'sun' : 'moon'} label={`Use the ${theme === 'dark' ? 'light' : 'dark'} theme`} onClick={() => setTheme(theme === 'dark' ? 'light' : 'dark')} />
        <IconButton icon="logout" label="Sign out" onClick={signOut} />
      </div>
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
