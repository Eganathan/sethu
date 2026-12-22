import { useState } from 'react'
import { api, download, setKey } from '../api.js'
import Button from '../components/Button.jsx'
import Confirm from '../components/Confirm.jsx'
import Secret from '../components/Secret.jsx'
import useLoad from '../components/useLoad.js'
import { myZone, zones } from '../schedule.js'

export default function Settings({ failed }) {
  const [asking, setAsking] = useState(false)
  const [fresh, setFresh] = useState('')
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)

  async function backup() {
    setBusy(true)
    setMessage('Preparing…')
    try {
      setMessage(`Saved ${await download('/backup')}`)
    } catch (failure) {
      setMessage(failed(failure))
    }
    setBusy(false)
  }

  return <>
    <div className="head">
      <h1>Settings</h1>
      <div className="actions">
        <a href="#/setup">Setup checklist</a>
      </div>
    </div>
    <section className="card">
      <h2>Your owner key</h2>
      <p className="muted">Replace it whenever you like. The old one stops working at once. Project keys are not affected.</p>
      <Button onClick={() => setAsking(true)}>Replace key</Button>
    </section>
    <Server failed={failed} />
    <section className="card">
      <h2>Backup now</h2>
      <p className="muted">One file with your data, definitions and webhook secrets. Keep it as safe as your key. To restore: stop Sethu, run sethu restore --file FILE --dir /opt/sethu, and start it again.</p>
      <Button disabled={busy} onClick={backup}>Download backup</Button>
      <p role="status">{message}</p>
    </section>
    {asking && <Confirm title="Replace your owner key?" label="Replace" variant="primary" failed={failed} onCancel={() => setAsking(false)} onConfirm={async () => {
      const { data } = await api('/owner/key', { method: 'POST' })
      setKey(data.key)
      setAsking(false)
      setFresh(data.key)
    }}><p>Anything still using the old key will be refused.</p></Confirm>}
    {fresh && <Secret title="Your new owner key" value={fresh} onClose={() => setFresh('')} />}
  </>
}

// Server is the choices that apply to every project.
function Server({ failed }) {
  const { data, error } = useLoad('/system', failed)
  return <>
    {error && <p className="alert" role="alert">{error}</p>}
    {data && <ServerForm system={data} failed={failed} />}
  </>
}

function ServerForm({ system, failed }) {
  const { settings, store_quota_bytes: quota, rate_per_minute: rate } = system
  const [firebase, setFirebase] = useState(settings.firebase_project)
  const [sites, setSites] = useState(settings.allowed_sites.join('\n'))
  const [days, setDays] = useState(settings.event_days)
  const [store, setStore] = useState(settings.store_mb || '')
  const [perMinute, setPerMinute] = useState(settings.rate_per_minute || '')
  const [chat, setChat] = useState(settings.telegram_chat)
  const [token, setToken] = useState('')
  const [tokenSet, setTokenSet] = useState(system.telegram_token_set)
  const [every, setEvery] = useState(settings.backup_every)
  const [aiKey, setAiKey] = useState('')
  const [aiKeySet, setAiKeySet] = useState(system.gemini_key_set)
  const [aiModel, setAiModel] = useState(settings.ai_model)
  const [aiPerDay, setAiPerDay] = useState(settings.ai_per_day || '')
  const [aiNote, setAiNote] = useState('')
  const [alerts, setAlerts] = useState(!settings.alerts_off)
  const [zone, setZone] = useState(settings.timezone)
  const [apiDomain, setApiDomain] = useState(settings.api_domain)
  const [passphrase, setPassphrase] = useState('')
  const [passSet, setPassSet] = useState(system.passphrase_set)
  const [trust, setTrust] = useState(settings.trust_proxy)
  const [blocked, setBlocked] = useState(settings.blocked.join('\n'))
  const [message, setMessage] = useState('')
  const [note, setNote] = useState('')

  async function send(path, done) {
    setNote('Sending…')
    try {
      const { data } = await api(path, { method: 'POST' })
      setNote(done(data))
    } catch (failure) {
      setNote(failed(failure))
    }
  }

  async function askAI() {
    setAiNote('Asking…')
    try {
      const { data } = await api('/ai', { method: 'POST', body: { prompt: 'Reply with the one word: ready' } })
      setAiNote(`${data.model} answered: ${data.text}`)
    } catch (failure) {
      setAiNote(failed(failure))
    }
  }

  async function save(event) {
    event.preventDefault()
    setMessage('')
    try {
      const { data } = await api('/settings', { method: 'PATCH', body: {
        timezone: zone, api_domain: apiDomain.trim(), telegram_chat: chat.trim(), alerts_off: !alerts, backup_every: every, trust_proxy: trust, blocked: blocked.split(/[\s,]+/).filter(Boolean),
        ai_model: aiModel.trim(), ai_per_day: Number(aiPerDay), ...(aiKey ? { gemini_key: aiKey.trim() } : {}),
        ...(token ? { telegram_token: token.trim() } : {}), ...(passphrase ? { backup_passphrase: passphrase } : {}),
        firebase_project: firebase.trim(), allowed_sites: sites.split('\n'),
        event_days: Number(days), store_mb: Number(store), rate_per_minute: Number(perMinute),
      } })
      setSites(data.allowed_sites.join('\n'))
      setBlocked(data.blocked.join('\n'))
      if (token) { setTokenSet(true); setToken('') }
      if (aiKey) { setAiKeySet(true); setAiKey('') }
      if (passphrase) { setPassSet(true); setPassphrase('') }
      setMessage('Settings saved.')
    } catch (failure) {
      setMessage(failed(failure))
    }
  }

  return <form onSubmit={save}>
    <section className="card">
      <h2>Time zone</h2>
      <p className="muted">New cron jobs and the dates in messages use it. Existing jobs keep their own.</p>
      <label>Time zone<select value={zone} onChange={e => setZone(e.target.value)}>{zones(zone).map(z => <option key={z} value={z}>{z || 'UTC'}</option>)}</select></label>
      {zone !== myZone() && <Button onClick={() => setZone(myZone())}>Use this browser’s: {myZone()}</Button>}
    </section>
    <section className="card">
      <h2>API domain (optional)</h2>
      <p className="muted">A second name, such as api.example.com, with short addresses like /blog/v1/posts and nothing else: no UI, no management, and your owner key is refused. Point it at this server first. You are on <code>{system.your_host}</code>.</p>
      <label>API domain<input value={apiDomain} onChange={e => setApiDomain(e.target.value)} placeholder="api.example.com" /></label>
    </section>
    <section className="card">
      <h2>Sign-in for your sites</h2>
      <p className="muted">One Firebase project serves every site. Sethu checks its sign-in tokens; anyone with an account in it counts as signed in, on any of your sites.</p>
      <label>Firebase project ID<input value={firebase} onChange={e => setFirebase(e.target.value)} placeholder="my-project-id" /></label>
      <label>Allowed websites, one on each line
        <textarea rows={4} value={sites} onChange={e => setSites(e.target.value)} placeholder={'example.com\n*.example.com\nhttp://localhost:3000'} />
        <small className="muted">Pages on these sites may call your tables. This does not stop scripts: keys and sign-in protect the data.</small>
      </label>
    </section>
    <section className="card">
      <h2>Telegram</h2>
      <p className="muted">Make a bot with @BotFather, send it a message, then use your chat’s number. Webhooks and jobs can then tell you things.</p>
      <label>Bot token {tokenSet && <small className="ok">one is saved</small>}
        <input type="password" autoComplete="off" value={token} onChange={e => setToken(e.target.value)} placeholder={tokenSet ? 'Leave empty to keep it' : '123456:ABC…'} />
      </label>
      <label>Default chat<input value={chat} onChange={e => setChat(e.target.value)} placeholder="123456789, @channel or -100…:topic" />
        <small className="muted">A project can name its own chat or topic under Edit. Every message is labelled, such as #blog #failure.</small>
      </label>
      <label className="check"><input type="checkbox" checked={alerts} onChange={e => setAlerts(e.target.checked)} /> Tell me when a webhook, job or backup fails (at most once an hour for each)</label>
      <Button onClick={() => send('/telegram/test', () => 'Sent. Look in Telegram.')}>Send a test message</Button>
    </section>
    <section className="card">
      <h2>AI model (Gemini)</h2>
      <p className="muted">Sethu keeps the key. A project key with “Ask the AI model” can then ask questions. On Google’s free tier what you send may be used to improve their products, so send nothing private unless billing is on.</p>
      <label>API key {aiKeySet && <small className="ok">one is saved</small>}
        <input type="password" autoComplete="off" value={aiKey} onChange={e => setAiKey(e.target.value)} placeholder={aiKeySet ? 'Leave empty to keep it' : 'From Google AI Studio'} />
      </label>
      <label>Model<input value={aiModel} onChange={e => setAiModel(e.target.value)} placeholder="gemini-helium" /></label>
      <label>Calls a day, at most<input type="number" min={1} max={10000} value={aiPerDay} onChange={e => setAiPerDay(e.target.value)} placeholder="50" /></label>
      <Button onClick={askAI}>Ask a test question (save first)</Button>
      <p role="status">{aiNote}</p>
    </section>
    <section className="card">
      <h2>Scheduled backup</h2>
      <p className="muted">Sent to your Telegram, encrypted with a passphrase. Without one you only get a reminder, since a plain backup holds every secret.</p>
      <label>How often<select value={every} onChange={e => setEvery(e.target.value)}>
        <option value="">Off</option><option value="weekly">Weekly</option><option value="monthly">Monthly</option>
      </select></label>
      <label>Passphrase {passSet && <small className="ok">one is saved</small>}
        <input type="password" autoComplete="new-password" minLength={12} value={passphrase} onChange={e => setPassphrase(e.target.value)} placeholder={passSet ? 'Leave empty to keep it' : 'At least 12 characters'} />
        <small className="muted">Keep a copy somewhere else: without it the files cannot be opened.</small>
      </label>
      <Button onClick={() => send('/backup/send', d => d.result === 'sent' ? 'Backup sent.' : 'Reminder sent (no passphrase saved, or the file is too big).')}>Send now</Button>
      <p role="status">{note}</p>
    </section>
    <Commands system={system} failed={failed} />
    <section className="card">
      <h2>Blocked addresses</h2>
      <p className="muted">Sethu sees your address as <code>{system.your_address}</code>. Behind a provider’s proxy, turn on the box below and check that this shows your own.</p>
      <label className="check"><input type="checkbox" checked={trust} onChange={e => setTrust(e.target.checked)} /> A proxy in front passes on the caller’s address</label>
      <label>Addresses or ranges to refuse
        <textarea rows={3} value={blocked} onChange={e => setBlocked(e.target.value)} placeholder={'203.0.113.7\n198.51.100.0/24'} />
      </label>
    </section>
    <section className="card">
      <h2>Limits</h2>
      <p className="muted">Raise them on a bigger server.</p>
      <label>Keep finished events for (days, 0 for ever)<input type="number" min={0} max={3650} value={days} onChange={e => setDays(e.target.value)} required /></label>
      <label>Store and tables per project (MB)<input type="number" min={1} max={100000} value={store} onChange={e => setStore(e.target.value)} placeholder={String(quota >> 20)} /></label>
      <label>Requests per minute for each key or webhook<input type="number" min={1} max={100000} value={perMinute} onChange={e => setPerMinute(e.target.value)} placeholder={String(rate)} /></label>
    </section>
    <div className="head">
      <p role="status">{message}</p>
      <Button type="submit" variant="primary">Save settings</Button>
    </div>
  </form>
}

// Commands lets the owner ask the bot for things, such as /status.
function Commands({ system, failed }) {
  const [on, setOn] = useState(system.commands_on)
  const [user, setUser] = useState(system.settings.telegram_user || '')
  const [senders, setSenders] = useState([])
  const [note, setNote] = useState('')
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
      <Button onClick={() => act(async () => { await api('/telegram/commands', { method: 'DELETE' }); setOn(false) }, 'Turned off.')}>Turn off</Button>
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
