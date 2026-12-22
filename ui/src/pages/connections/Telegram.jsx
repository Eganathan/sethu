import { useState } from 'react'
import { api } from '../../api.js'
import Button from '../../components/Button.jsx'
import Confirm from '../../components/Confirm.jsx'
import Saved from '../../components/Saved.jsx'
import useSave from './useSave.js'

export default function Telegram({ system, failed, reload }) {
  const { telegram_chat: chat, alerts_off: quiet } = system.settings
  const [note, setNote] = useState('')

  async function test() {
    setNote('Sending…')
    try {
      await api('/telegram/test', { method: 'POST' })
      setNote('Sent. Look in Telegram.')
    } catch (failure) {
      setNote(failed(failure))
    }
  }

  return <>
    <Saved title="Your bot" ready={system.telegram_token_set && chat !== ''} status={note}
      rows={[['Bot token', system.telegram_token_set && 'Saved, hidden'], ['Default chat', chat], ['Failure alerts', quiet ? 'Off' : 'On']]}
      actions={<Button onClick={test}>Send a test message</Button>}>
      {done => <Bot system={system} failed={failed} reload={reload} done={done} />}
    </Saved>
    <Commands system={system} failed={failed} />
  </>
}

function Bot({ system, failed, reload, done }) {
  const [chat, setChat] = useState(system.settings.telegram_chat)
  const [token, setToken] = useState('')
  const [alerts, setAlerts] = useState(!system.settings.alerts_off)
  const [found, setFound] = useState([])
  const [note, setNote] = useState('')
  const [error, save] = useSave(failed, reload)
  const tokenSet = system.telegram_token_set

  async function find() {
    setNote('Looking…')
    try {
      const { data } = await api('/telegram/senders', { method: 'POST' })
      setFound(data)
      setNote(data.length ? 'Choose yourself, then Save.' : 'Nothing yet. Open your bot in Telegram, press Start or send it a message, and try again.')
    } catch (failure) {
      setNote(failed(failure))
    }
  }

  // With only the token saved the form stays, so the chat can be found next.
  const submit = e => {
    e.preventDefault()
    save({ telegram_chat: chat.trim(), alerts_off: !alerts, ...(token ? { telegram_token: token.trim() } : {}) },
      message => { setToken(''); setNote(message); if (chat.trim()) done(message) })
  }

  return <form onSubmit={submit}>
    <ol className="steps">
      <li>In Telegram, open <a href="https://t.me/BotFather" target="_blank" rel="noreferrer">@BotFather</a>, send <code>/newbot</code> and follow it. It replies with a token: paste it below and <b>Save</b>.</li>
      <li>Open your new bot and press <b>Start</b>.</li>
      <li>Press <b>Find my chat number</b>, choose yourself, and <b>Save</b>.</li>
      <li>Press <b>Send a test message</b>.</li>
    </ol>
    <label>Bot token
      <input type="password" autoComplete="off" value={token} onChange={e => setToken(e.target.value)} placeholder={tokenSet ? 'Leave empty to keep the saved one' : '123456:ABC…'} />
    </label>
    <label>Default chat<input value={chat} onChange={e => setChat(e.target.value)} placeholder="123456789, @channel or -100…:topic" />
      <small className="muted">A project can name its own chat or topic under Edit. Every message is labelled, such as #blog #failure.</small>
    </label>
    <label className="check"><input type="checkbox" checked={alerts} onChange={e => setAlerts(e.target.checked)} /> Tell me when a webhook, job or backup fails (at most once an hour for each)</label>
    <div className="actions">
      <Button type="submit" variant="primary">Save</Button>
      <Button onClick={find} disabled={!tokenSet}>Find my chat number</Button>
    </div>
    {found.length > 0 && <div className="actions">{found.map(f => <Button key={f.id} onClick={() => { setChat(f.id); setFound([]); setNote('Now press Save.') }}>{f.name || 'Unnamed'} ({f.id})</Button>)}</div>}
    <p role="status">{error} {note}</p>
  </form>
}

// Commands lets the owner ask the bot for things, such as /status.
function Commands({ system, failed }) {
  const [on, setOn] = useState(system.commands_on)
  const [user, setUser] = useState(system.settings.telegram_user || '')
  const [senders, setSenders] = useState([])
  const [note, setNote] = useState('')
  const [asking, setAsking] = useState(false)
  const here = window.location.origin

  async function act(work, done) {
    setNote('Working…')
    try {
      await work()
      setNote(done)
    } catch (failure) {
      setNote(failed(failure))
    }
  }

  return <section className="card">
    <h2>Telegram commands</h2>
    <p className="muted">Ask your bot for <code>/status</code> or <code>/failures</code>, or <code>/run</code>, <code>/pause</code> and <code>/resume</code> a job. Only your account is answered. Save the bot token above first.</p>
    {on ? <>
      <p className="ok">On, for user {user}.</p>
      <Button onClick={() => setAsking(true)}>Turn off</Button>
      {asking && <Confirm title="Turn off Telegram commands?" label="Turn off" failed={failed} onCancel={() => setAsking(false)} onConfirm={async () => {
        await api('/telegram/commands', { method: 'DELETE' })
        setAsking(false)
        setOn(false)
        setNote('Turned off.')
      }}><p>Your bot stops answering /status, /run and the rest.</p></Confirm>}
    </> : <>
      <label>Your Telegram user ID<input value={user} onChange={e => setUser(e.target.value.trim())} inputMode="numeric" /></label>
      <Button onClick={() => act(async () => setSenders((await api('/telegram/senders', { method: 'POST' })).data), 'Send your bot a message first if you are not listed.')}>Find my ID</Button>
      <div className="chips">{senders.map(s => <Button key={s.id} variant="text" onClick={() => setUser(s.id)}>{s.name} · {s.id}</Button>)}</div>
      {!here.startsWith('https:') && <p className="warn">Telegram needs a public https address; you are on {here}.</p>}
      <Button variant="primary" onClick={() => act(async () => { await api('/telegram/commands', { method: 'POST', body: { url: here, user_id: user } }); setOn(true) }, 'Commands are on. Try /status.')}>Turn on</Button>
      <p className="muted">A bot delivers to one address: do not use this bot for another webhook.</p>
    </>}
    <p role="status">{note}</p>
  </section>
}
