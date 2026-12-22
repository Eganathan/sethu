import { useCallback, useEffect, useState } from 'react'
import { api, getKey, setKey } from './api.js'
import SignIn from './pages/SignIn.jsx'
import IconButton, { Icon } from './components/IconButton.jsx'
import { helpFor } from './help.js'
import Projects from './pages/Projects.jsx'
import Project from './pages/Project.jsx'
import Settings from './pages/Settings.jsx'
import Health from './pages/Health.jsx'
import Setup from './pages/Setup.jsx'
import Scripts from './pages/Scripts.jsx'
import Connections from './pages/Connections.jsx'
import Artifacts from './pages/Artifacts.jsx'
import Search from './components/Search.jsx'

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

  const signOut = useCallback(() => {
    api('/owner/session', { method: 'DELETE' }).catch(() => {}) // ends it on the server too
    setKey('')
    setSignedIn(false)
  }, [])
  // Any page that is refused sends the owner back to sign in.
  const failed = useCallback(error => {
    if (error.status === 401) { signOut(); return '' }
    return error.message
  }, [signOut])

  if (!signedIn) return <SignIn onSignedIn={() => setSignedIn(true)} />

  const [section, name, tab, sub, view] = route
  const at = ['settings', 'health', 'setup', 'scripts', 'connections', 'artifacts'].includes(section) ? section : 'projects'
  // Setup lives under Settings in the rail.
  const tabbed = at === 'setup' || at === 'health' ? 'settings' : at
  const place = (id, icon, label) => <a href={id === 'projects' ? '#/' : `#/${id}`} aria-current={tabbed === id ? 'page' : undefined}>
    <Icon name={icon} /><span>{label}</span>
  </a>
  return <>
    <header className="rail">
      <a className="brand" href="#/"><img src="https://projects.eknath.dev/img/sethu/logo.svg" alt="" width="40" height="40" />Sethu</a>
      <nav aria-label="Main">
        {place('projects', 'projects', 'Projects')}
        {place('scripts', 'scripts', 'Scripts')}
        {place('connections', 'plug', 'Connections')}
        {place('artifacts', 'artifacts', 'Artifacts')}
        <div className="rail-end">
          {place('settings', 'settings', 'Settings')}
        </div>
      </nav>
    </header>
    <div className="top">
      <Search />
      <div className="bar-icons">
        <IconButton icon="help" label="Help for this screen (opens the guide)" href={helpFor(route)} />
        <IconButton icon={theme === 'dark' ? 'sun' : 'moon'} label={`Use the ${theme === 'dark' ? 'light' : 'dark'} theme`} onClick={() => setTheme(theme === 'dark' ? 'light' : 'dark')} />
        <IconButton icon="logout" label="Sign out" onClick={signOut} />
      </div>
    </div>
    <main>
      {at === 'scripts' ? <Scripts failed={failed} />
        : at === 'connections' ? <Connections key={name || ''} which={name || ''} failed={failed} />
        : at === 'artifacts' ? <Artifacts key={name || ''} which={name || ''} failed={failed} />
        : at === 'setup' ? <Setup failed={failed} />
        : at === 'settings' ? <Settings failed={failed} />
        : at === 'health' ? <Health failed={failed} />
          : section === 'projects' && name ? <Project key={name} name={name} tab={tab || 'activity'} sub={sub || ''} view={view || ''} failed={failed} />
            : <Projects failed={failed} />}
    </main>
  </>
}
