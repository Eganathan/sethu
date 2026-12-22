import { useState } from 'react'
import { api, download, setKey } from '../api.js'
import Button from '../components/Button.jsx'
import Confirm from '../components/Confirm.jsx'
import KeyList from '../components/KeyList.jsx'
import Saved from '../components/Saved.jsx'
import Secret from '../components/Secret.jsx'
import useLoad from '../components/useLoad.js'
import { myZone, zones } from '../schedule.js'
import useSave from './connections/useSave.js'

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
    <section className="card" aria-label="Sethu keys">
      <div className="head">
        <h2>Sethu keys</h2>
        <a href="https://raw.githubusercontent.com/Eganathan/sethu/master/docs/openapi.json" target="_blank" rel="noreferrer">API description</a>
      </div>
      <KeyList base="/keys" failed={failed} initial={['ai.use']}
        choices={[['ai.use', 'Ask the AI model (costs you money)'], ['announce.send', 'Post announcements to your channel']]}
        about="For your agents and tools: the AI model and announcements, in no project. Project data needs a project’s own key." />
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
  const { data: system, error, reload } = useLoad('/system', failed)
  const [note, setNote] = useState('')
  if (error) return <p className="alert" role="alert">{error}</p>
  if (!system) return null
  const { settings, store_quota_bytes: quota, rate_per_minute: rate } = system
  const form = (Form, done) => <Form system={system} failed={failed} reload={reload} done={done} />
  const often = { '': 'Off', weekly: 'Weekly', monthly: 'Monthly' }[settings.backup_every]

  async function send() {
    setNote('Sending…')
    try {
      const { data } = await api('/backup/send', { method: 'POST' })
      setNote(data.result === 'sent' ? 'Backup sent.' : 'Reminder sent (no passphrase saved, or the file is too big).')
    } catch (failure) {
      setNote(failed(failure))
    }
  }

  return <>
    <Saved title="Time zone" about="New cron jobs and the dates in messages use it. Existing jobs keep their own." rows={[['Time zone', settings.timezone || 'UTC']]}>
      {done => form(Zone, done)}
    </Saved>
    <Saved title="API domain" rows={[['Domain', settings.api_domain]]}
      about={`Optional. A second name, such as api.example.com, with short addresses like /blog/v1/posts and nothing else: no UI, no management, and your owner key is refused. Point it at this server first. You are on ${system.your_host}.`}>
      {done => form(Domain, done)}
    </Saved>
    <Saved title="Scheduled backup" status={note} about="Sent to your Telegram, encrypted with a passphrase. Without one you only get a reminder, since a plain backup holds every secret."
      rows={[['How often', often], ['Passphrase', system.passphrase_set && 'Saved, hidden'], ['Telegram', system.telegram_token_set && settings.telegram_chat ? 'Connected' : <a href="#/connections/telegram">Set it up</a>]]}
      actions={<Button onClick={send}>Send now</Button>}>
      {done => form(Backups, done)}
    </Saved>
    <Saved title="Blocked addresses" about={`Sethu sees your address as ${system.your_address}.`}
      rows={[['Behind a proxy', settings.trust_proxy ? 'Yes' : 'No'], ['Refused', settings.blocked.join(', ')]]}>
      {done => form(Blocked, done)}
    </Saved>
    <Saved title="Limits" about="Raise them on a bigger server."
      rows={[['Keep finished events', settings.event_days ? `${settings.event_days} days` : 'For ever'], ['Storage per project', `${settings.store_mb || quota >> 20} MB`], ['Requests a minute', String(settings.rate_per_minute || rate)]]}>
      {done => form(Limits, done)}
    </Saved>
  </>
}

// Fields is one card's form: what it sends is all it changes.
function Fields({ body, failed, reload, done, children }) {
  const [error, save] = useSave(failed, reload)
  return <form onSubmit={e => { e.preventDefault(); save(body(), done) }}>
    {children}
    <div className="actions"><Button type="submit" variant="primary">Save</Button></div>
    <p role="status">{error}</p>
  </form>
}

function Zone({ system, ...save }) {
  const [zone, setZone] = useState(system.settings.timezone)
  return <Fields {...save} body={() => ({ timezone: zone })}>
    <label>Time zone<select value={zone} onChange={e => setZone(e.target.value)}>{zones(zone).map(z => <option key={z} value={z}>{z || 'UTC'}</option>)}</select></label>
    {zone !== myZone() && <Button onClick={() => setZone(myZone())}>Use this browser’s: {myZone()}</Button>}
  </Fields>
}

function Domain({ system, ...save }) {
  const [domain, setDomain] = useState(system.settings.api_domain)
  return <Fields {...save} body={() => ({ api_domain: domain.trim() })}>
    <label>API domain<input value={domain} onChange={e => setDomain(e.target.value)} placeholder="api.example.com" /></label>
  </Fields>
}

function Backups({ system, ...save }) {
  const [every, setEvery] = useState(system.settings.backup_every)
  const [passphrase, setPassphrase] = useState('')
  return <Fields {...save} body={() => ({ backup_every: every, ...(passphrase ? { backup_passphrase: passphrase } : {}) })}>
    <label>How often<select value={every} onChange={e => setEvery(e.target.value)}>
      <option value="">Off</option><option value="weekly">Weekly</option><option value="monthly">Monthly</option>
    </select></label>
    <label>Passphrase
      <input type="password" autoComplete="new-password" minLength={12} value={passphrase} onChange={e => setPassphrase(e.target.value)} placeholder={system.passphrase_set ? 'Leave empty to keep the saved one' : 'At least 12 characters'} />
      <small className="muted">Keep a copy somewhere else: without it the files cannot be opened.</small>
    </label>
  </Fields>
}

function Blocked({ system, ...save }) {
  const [trust, setTrust] = useState(system.settings.trust_proxy)
  const [blocked, setBlocked] = useState(system.settings.blocked.join('\n'))
  return <Fields {...save} body={() => ({ trust_proxy: trust, blocked: blocked.split(/[\s,]+/).filter(Boolean) })}>
    <label className="check"><input type="checkbox" checked={trust} onChange={e => setTrust(e.target.checked)} /> A proxy in front passes on the caller’s address</label>
    <p className="muted">Behind a provider’s proxy, turn this on and check that the address above is your own.</p>
    <label>Addresses or ranges to refuse
      <textarea rows={3} value={blocked} onChange={e => setBlocked(e.target.value)} placeholder={'203.0.113.7\n198.51.100.0/24'} />
    </label>
  </Fields>
}

function Limits({ system, ...save }) {
  const { settings, store_quota_bytes: quota, rate_per_minute: rate } = system
  const [days, setDays] = useState(settings.event_days)
  const [store, setStore] = useState(settings.store_mb || '')
  const [perMinute, setPerMinute] = useState(settings.rate_per_minute || '')
  return <Fields {...save} body={() => ({ event_days: Number(days), store_mb: Number(store), rate_per_minute: Number(perMinute) })}>
    <label>Keep finished events for (days, 0 for ever)<input type="number" min={0} max={3650} value={days} onChange={e => setDays(e.target.value)} required /></label>
    <label>Store and tables per project (MB)<input type="number" min={1} max={100000} value={store} onChange={e => setStore(e.target.value)} placeholder={String(quota >> 20)} /></label>
    <label>Requests per minute for each key or webhook<input type="number" min={1} max={100000} value={perMinute} onChange={e => setPerMinute(e.target.value)} placeholder={String(rate)} /></label>
  </Fields>
}
