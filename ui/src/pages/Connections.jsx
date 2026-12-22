import useLoad from '../components/useLoad.js'
import Telegram from './connections/Telegram.jsx'
import Ai from './connections/Ai.jsx'
import SignInSites from './connections/SignInSites.jsx'

// The outside services Sethu talks to. Each has a page of its own.
const connections = [
  ['telegram', 'Telegram', 'Messages, failure alerts, commands and backups.', Telegram,
    s => s.telegram_token_set && !!s.settings.telegram_chat],
  ['ai', 'AI model', 'Ask Gemini from your projects. You pay Google, if at all.', Ai, s => s.gemini_key_set],
  ['signin', 'Sign-in', 'Let people with a Firebase account use your sites.', SignInSites, s => !!s.settings.firebase_project],
]

export default function Connections({ which, failed }) {
  const { data, error, reload } = useLoad('/system', failed)
  if (error) return <p className="alert" role="alert">{error}</p>
  if (!data) return <p className="muted" role="status">Loading…</p>

  const chosen = connections.find(([id]) => id === which)
  if (chosen) {
    const [, title, , Page] = chosen
    return <>
      <div className="head">
        <h1>{title}</h1>
        <a href="#/connections">All connections</a>
      </div>
      <Page system={data} failed={failed} reload={reload} />
    </>
  }

  return <>
    <div className="head"><h1>Connections</h1></div>
    <ul className="grid">
      {connections.map(([id, title, about, , on]) => <li key={id}>
        <a className="card link" href={`#/connections/${id}`}>
          <strong>{title}</strong>
          <span className="muted">{about}</span>
          <span className={on(data) ? 'badge ok' : 'badge muted'}>{on(data) ? 'Connected' : 'Not set up'}</span>
        </a>
      </li>)}
    </ul>
  </>
}
