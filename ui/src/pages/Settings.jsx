import { useState } from 'react'
import { api, download, setKey } from '../api.js'
import Button from '../components/Button.jsx'
import Confirm from '../components/Confirm.jsx'
import Secret from '../components/Secret.jsx'
import useLoad from '../components/useLoad.js'
import { myZone, zones } from '../schedule.js'

export default function Settings({ failed, theme, setTheme, signOut }) {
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
        <a href="#/health">Health</a>
        <a href="#/setup">Setup checklist</a>
      </div>
    </div>
    <section className="card">
      <h2>This browser</h2>
      <div className="actions">
        <Button onClick={() => setTheme(theme === 'dark' ? 'light' : 'dark')}>Use the {theme === 'dark' ? 'light' : 'dark'} theme</Button>
        <Button onClick={signOut}>Sign out</Button>
      </div>
    </section>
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
      const { data: system } = await api('/system')
      const { data } = await api('/owner/key', { method: 'POST' })
      if (!system.two_factor) setKey(data.key) // otherwise the session carries on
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
  const [days, setDays] = useState(settings.event_days)
  const [store, setStore] = useState(settings.store_mb || '')
  const [perMinute, setPerMinute] = useState(settings.rate_per_minute || '')
  const [every, setEvery] = useState(settings.backup_every)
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

  async function save(event) {
    event.preventDefault()
    setMessage('')
    try {
      const { data } = await api('/settings', { method: 'PATCH', body: {
        timezone: zone, api_domain: apiDomain.trim(), backup_every: every, trust_proxy: trust, blocked: blocked.split(/[\s,]+/).filter(Boolean),
        ...(passphrase ? { backup_passphrase: passphrase } : {}),
        event_days: Number(days), store_mb: Number(store), rate_per_minute: Number(perMinute),
      } })
      setBlocked(data.blocked.join('\n'))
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
      <h2>Scheduled backup</h2>
      <p className="muted">Sent to your Telegram, encrypted with a passphrase. Without one you only get a reminder, since a plain backup holds every secret.</p>
      {!(system.telegram_token_set && settings.telegram_chat) && <p className="warn">Telegram is not connected yet. <a href="#/connections/telegram">Set it up</a></p>}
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
