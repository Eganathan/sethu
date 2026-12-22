import { useState } from 'react'
import { api } from '../api.js'
import Button from './Button.jsx'
import Confirm from './Confirm.jsx'
import IconButton from './IconButton.jsx'
import FormDialog from './FormDialog.jsx'
import Secret from './Secret.jsx'
import useLoad from './useLoad.js'
import { when } from '../util.js'

// The keys under one address, with what each may do.
export default function KeyList({ base, about, choices, initial, failed }) {
  const { data: keys, error, reload } = useLoad(base, failed)
  const [adding, setAdding] = useState(false)
  const [revoking, setRevoking] = useState(null)
  const [shown, setShown] = useState('')

  return <>
    <div className="head">
      <p className="muted">{about}</p>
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
          : <span className="actions end"><IconButton icon="revoke" danger label="Revoke" of={k.name} onClick={() => setRevoking(k)} /></span>}
      </li>)}
    </ul>
    {adding && <Form base={base} choices={choices} initial={initial} failed={failed} onClose={() => setAdding(false)} onSaved={async key => { await reload(); setAdding(false); setShown(key) }} />}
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

function Form({ base, choices, initial, failed, onClose, onSaved }) {
  const [name, setName] = useState('')
  const [chosen, setChosen] = useState(initial)
  const [addresses, setAddresses] = useState('')
  const toggle = id => setChosen(c => c.includes(id) ? c.filter(x => x !== id) : [...c, id])

  return <FormDialog title="New key" submitLabel="Create" failed={failed} onClose={onClose} onSubmit={async () => {
    const { data } = await api(base, { method: 'POST', body: { name, scopes: chosen, addresses: addresses.split(/[\s,]+/).filter(Boolean) } })
    await onSaved(data.key)
  }}>
    <label>Name<input value={name} onChange={e => setName(e.target.value.toLowerCase().replace(/\s+/g, '-'))} pattern="[a-z][a-z0-9\-]{1,39}" maxLength={40} required autoFocus /></label>
    <fieldset>
      <legend>It may</legend>
      {choices.map(([id, text]) => <label className="check" key={id}>
        <input type="checkbox" checked={chosen.includes(id)} onChange={() => toggle(id)} /> {text} <code className="muted">{id}</code>
      </label>)}
    </fieldset>
    <label>Only from these addresses (optional)
      <input value={addresses} onChange={e => setAddresses(e.target.value)} placeholder="203.0.113.7, 198.51.100.0/24" />
      <small className="muted">For a server with a fixed address. Leave empty to work from anywhere.</small>
    </label>
  </FormDialog>
}
