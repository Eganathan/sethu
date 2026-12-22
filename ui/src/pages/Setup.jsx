import { useState } from 'react'
import { api } from '../api.js'
import Button from '../components/Button.jsx'
import useLoad from '../components/useLoad.js'

// Setup is the list of things to do on a new server, each ticked when done.
export default function Setup({ failed }) {
  const { data: s, error, reload } = useLoad('/system', failed)
  const [note, setNote] = useState('')
  if (error) return <p className="alert" role="alert">{error}</p>
  if (!s) return <p className="muted" role="status">Loading…</p>

  const { host, origin, protocol } = window.location
  const local = /^(localhost|127\.0\.0\.1)(:|$)/.test(host)
  const telegram = s.telegram_token_set && !!s.settings.telegram_chat

  async function removeKeyFile() {
    try {
      await api('/owner/key-file', { method: 'DELETE' })
      await reload()
    } catch (failure) {
      setNote(failed(failure))
    }
  }

  const steps = [
    ['Keep your owner key safe', !s.key_file,
      s.key_file ? <>
        <p>The first key is still in a file on the server. Save it in a password manager, then remove the file.</p>
        <Button onClick={removeKeyFile}>I have saved it: delete the file</Button>
      </> : <p>The key file is gone. You can replace the key in <a href="#/settings">Settings</a>.</p>],
    ['Create a project', s.projects > 0,
      <p>A project holds its own tables, store, webhooks, jobs and keys. <a href="#/">Projects</a></p>],
    ['Reach it over HTTPS', protocol === 'https:',
      <p>You are on <code>{origin}</code>. {local ? 'That is this computer only. On a server, point a domain at it through a proxy that handles HTTPS.'
        : protocol === 'https:' ? 'Good.' : 'Put HTTPS in front before using your key over a network.'}</p>],
    ['Get told when something fails', telegram,
      <p>Add a Telegram bot in <a href="#/connections/telegram">Connections</a> and send a test message.</p>],
    ['Schedule a backup', !!s.settings.backup_every,
      <p>Weekly or monthly to Telegram, encrypted with a passphrase. <a href="#/settings">Settings</a></p>],
    ['Sign-in for your websites (optional)', !!s.settings.firebase_project,
      <p>Only if web apps will call your tables. <a href="#/connections/signin">Connections</a></p>],
  ]
  const done = steps.filter(([, ok]) => ok).length

  return <>
    <div className="head">
      <h1>Set up Sethu</h1>
      <p className="muted">{done} of {steps.length} done</p>
    </div>
    <p role="status">{note}</p>
    <ol className="list">
      {steps.map(([title, ok, body]) => <li className="card step" key={title}>
        <strong>{title}</strong>
        <span className={ok ? 'ok' : 'muted'}>{ok ? 'done' : 'to do'}</span>
        <div>{body}</div>
      </li>)}
    </ol>
  </>
}
