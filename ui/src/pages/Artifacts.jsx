import useLoad from '../components/useLoad.js'
import Announcements from './artifacts/Announcements.jsx'
import SignInCode from './artifacts/SignInCode.jsx'
import Smriti from './artifacts/Smriti.jsx'

// Extras that are off, and out of the way, until you add them.
const artifacts = [
  ['announce', 'Announcements', 'Post to your Telegram channel, from here or from your agents.', s => s.settings.announce_channel !== '', Announcements],
  ['smriti', 'Smriti', 'What your agents should remember about you, kept in your own repository.', s => Boolean(s.settings.smriti_repo), Smriti],
  ['signin-code', 'Sign-in code', 'Signing in also needs a code your bot sends you.', s => s.two_factor, SignInCode],
]

export default function Artifacts({ which, failed }) {
  const { data: system, error, reload } = useLoad('/system', failed)
  if (error) return <p className="alert" role="alert">{error}</p>
  if (!system) return <p className="muted" role="status">Loading…</p>
  const chosen = artifacts.find(([id]) => id === which)
  if (chosen) {
    const [, title, , , Page] = chosen
    return <>
      <div className="head"><h1>{title}</h1><a href="#/artifacts">All artifacts</a></div>
      <Page system={system} failed={failed} reload={reload} />
    </>
  }
  return <>
    <div className="head"><h1>Artifacts</h1></div>
    <ul className="grid">
      {artifacts.map(([id, title, about, added]) => <li key={id}>
        <a className="card link" href={`#/artifacts/${id}`}>
          <strong>{title}</strong><span className="muted">{about}</span><span className={added(system) ? 'badge ok' : 'badge muted'}>{added(system) ? 'Added' : 'Not added'}</span>
        </a>
      </li>)}
    </ul>
  </>
}
