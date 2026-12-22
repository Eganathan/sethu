import { useState } from 'react'
import { api } from '../../api.js'
import Button from '../../components/Button.jsx'
import Confirm from '../../components/Confirm.jsx'
import FormDialog from '../../components/FormDialog.jsx'
import Secret from '../../components/Secret.jsx'
import useLoad from '../../components/useLoad.js'
import { when } from '../../util.js'

const scopes = [
  ['data.read', 'Read table rows'], ['data.write', 'Write and delete table rows'],
  ['store.read', 'Read stored items'], ['store.write', 'Write and delete stored items'],
  ['events.read', 'Read events'], ['events.write', 'Replay and delete events'],
  ['jobs.read', 'List cron jobs'], ['jobs.run', 'Run a job'], ['ops.read', 'Read event counts'],
  ['ai.use', 'Ask the AI model (costs you money)'],
  ['announce.send', 'Post announcements to your channel'],
]

// Signing lets the project's apps check that an event came from this server.
function Signing({ path, on, failed, reload }) {
  const [asking, setAsking] = useState('')
  const [shown, setShown] = useState('')
  return <section className="card">
    <h2>Signing secret</h2>
    <p className="muted">{on ? 'Events sent on to your apps are signed with X-Sethu-Signature.' : 'Events sent on to your apps are not signed yet.'} The API page shows how an app checks it.</p>
    <div className="actions">
      <Button onClick={() => setAsking('new')}>{on ? 'Replace secret' : 'Create secret'}</Button>
      {on && <Button variant="text" onClick={() => setAsking('remove')}>Stop signing</Button>}
    </div>
    {asking && <Confirm title={asking === 'new' ? (on ? 'Replace the signing secret?' : 'Sign events?') : 'Stop signing?'}
      label={asking === 'new' ? 'Continue' : 'Stop'} variant={asking === 'new' ? 'primary' : undefined} failed={failed} onCancel={() => setAsking('')} onConfirm={async () => {
        const answer = await api(`${path}/signing-secret`, { method: asking === 'new' ? 'POST' : 'DELETE' })
        await reload()
        setAsking('')
        if (answer) setShown(answer.data.secret)
      }}><p>Apps that check the signature need the new state at the same time.</p></Confirm>}
    {shown && <Secret title="Signing secret" value={shown} onClose={() => setShown('')}><p className="muted">Give it to the app that receives the events.</p></Secret>}
  </section>
}

export default function Keys({ path, signing, failed, reload: reloadProject }) {
  const base = `${path}/keys`
  const { data: keys, error, reload } = useLoad(base, failed)
  const [adding, setAdding] = useState(false)
  const [revoking, setRevoking] = useState(null)
  const [shown, setShown] = useState('')

  return <>
    <Signing path={path} on={signing} failed={failed} reload={reloadProject} />
    <div className="head">
      <p className="muted">For your apps and scripts. A key works only inside this project.</p>
      <Button variant="primary" onClick={() => setAdding(true)}>New key</Button>
    </div>
    {error && <p className="alert" role="alert">{error}</p>}
    {keys?.length === 0 && <p className="card muted">No keys yet.</p>}
    <ul className="list">
      {keys?.map(k => <li className="card" key={k.id}>
        <strong>{k.name}</strong>
        <span className="muted">{k.scopes.join(', ')}</span>
        <span className="muted">made {when(k.created_at)}</span>
        {k.addresses && <span className="muted">only from {k.addresses}</span>}
        {k.revoked_at
          ? <span className="warn">revoked {when(k.revoked_at)}</span>
          : <span className="actions end"><Button variant="danger" onClick={() => setRevoking(k)}>Revoke</Button></span>}
      </li>)}
    </ul>
    {adding && <Form base={base} failed={failed} onClose={() => setAdding(false)} onSaved={async key => { await reload(); setAdding(false); setShown(key) }} />}
    {revoking && <Confirm title={`Revoke ${revoking.name}?`} label="Revoke" failed={failed} onCancel={() => setRevoking(null)} onConfirm={async () => {
      await api(`${base}/${revoking.id}`, { method: 'DELETE' })
      await reload()
      setRevoking(null)
    }}><p>Anything using it is refused at once. To rotate a key, make the new one first.</p></Confirm>}
    {shown && <Secret title="Your new key" value={shown} onClose={() => setShown('')}>
      <p className="muted">Send it in the <code>X-API-Key</code> header. Keep it out of browser and app code.</p>
    </Secret>}
  </>
}

function Form({ base, failed, onClose, onSaved }) {
  const [name, setName] = useState('')
  const [chosen, setChosen] = useState(['data.read', 'data.write'])
  const [addresses, setAddresses] = useState('')
  const toggle = id => setChosen(c => c.includes(id) ? c.filter(x => x !== id) : [...c, id])

  return <FormDialog title="New key" submitLabel="Create" failed={failed} onClose={onClose} onSubmit={async () => {
    const { data } = await api(base, { method: 'POST', body: { name, scopes: chosen, addresses: addresses.split(/[\s,]+/).filter(Boolean) } })
    await onSaved(data.key)
  }}>
    <label>Name<input value={name} onChange={e => setName(e.target.value.toLowerCase().replace(/\s+/g, '-'))} pattern="[a-z][a-z0-9\-]{1,39}" maxLength={40} required autoFocus /></label>
    <fieldset>
      <legend>It may</legend>
      {scopes.map(([id, text]) => <label className="check" key={id}>
        <input type="checkbox" checked={chosen.includes(id)} onChange={() => toggle(id)} /> {text} <code className="muted">{id}</code>
      </label>)}
    </fieldset>
    <label>Only from these addresses (optional)
      <input value={addresses} onChange={e => setAddresses(e.target.value)} placeholder="203.0.113.7, 198.51.100.0/24" />
      <small className="muted">For a server with a fixed address. Leave empty to work from anywhere.</small>
    </label>
  </FormDialog>
}
