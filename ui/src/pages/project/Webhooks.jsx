import { useState } from 'react'
import { api } from '../../api.js'
import Button from '../../components/Button.jsx'
import Confirm from '../../components/Confirm.jsx'
import FormDialog from '../../components/FormDialog.jsx'
import Secret, { CopyButton } from '../../components/Secret.jsx'
import HandlerFields from './HandlerFields.jsx'

const ways = {
  signature: 'Signature (GitHub and similar)',
  telegram: 'Secret header (Telegram)',
  address: 'Secret address (only if the sender can do neither)',
  none: 'Nothing: accepts anyone',
}

export default function Webhooks({ path, hooks, failed, reload }) {
  const [editing, setEditing] = useState(null) // a hook, or {} for a new one
  const [deleting, setDeleting] = useState('')
  const [renewing, setRenewing] = useState('')
  const [shown, setShown] = useState(null)
  const base = `${path}/webhooks`

  return <>
    <div className="head">
      <p className="muted">An address other services call. Each one proves who it is in its own way.</p>
      <Button variant="primary" onClick={() => setEditing({})}>New webhook</Button>
    </div>
    {!hooks.length && <p className="card muted">No webhooks yet.</p>}
    <ul className="list">
      {hooks.map(h => <li className="card" key={h.name}>
        <strong>{h.name}</strong>
        <code>{window.location.origin + h.path}{h.verify === 'address' ? '/…' : ''}</code>
        <span className="muted">{ways[h.verify]} → {h.handler === 'log' ? 'record' : h.handler === 'telegram' ? 'Telegram' : h.callback_url}</span>
        {!h.ready && <span className="warn">No secret: every delivery is refused.</span>}
        {h.verify === 'none' && <span className="warn">Unprotected.</span>}
        <span className="actions end">
          {h.verify !== 'address' && <CopyButton text={window.location.origin + h.path} label="Copy address" />}
          <Button onClick={() => setEditing(h)}>Edit</Button>
          {h.verify !== 'none' && <Button onClick={() => setRenewing(h.name)}>New secret</Button>}
          <Button variant="text" onClick={() => setDeleting(h.name)}>Delete</Button>
        </span>
      </li>)}
    </ul>

    {editing && <Form base={base} path={path} hook={editing} failed={failed} onClose={() => setEditing(null)}
      onSaved={async data => { await reload(); setEditing(null); if (data.secret) setShown(data) }} />}
    {deleting && <Confirm title={`Delete ${deleting}?`} failed={failed} onCancel={() => setDeleting('')} onConfirm={async () => {
      await api(`${base}/${deleting}`, { method: 'DELETE' })
      await reload()
      setDeleting('')
    }}><p>Its address stops working at once. Events already received stay.</p></Confirm>}
    {renewing && <Confirm title={`New secret for ${renewing}?`} label="Replace" variant="primary" failed={failed} onCancel={() => setRenewing('')} onConfirm={async () => {
      const { data } = await api(`${base}/${renewing}/secret`, { method: 'POST' })
      await reload()
      setRenewing('')
      setShown(data)
    }}><p>The sender must be given the new one, or its deliveries are refused.</p></Confirm>}
    {shown && <Revealed data={shown} onClose={() => setShown(null)} />}
  </>
}

function Revealed({ data: { webhook, secret }, onClose }) {
  const url = window.location.origin + webhook.path
  if (webhook.verify === 'address') {
    return <Secret title="Your secret address" value={url} onClose={onClose}>
      <p className="muted">Give this whole address to the sender. Anyone who has it can use it.</p>
    </Secret>
  }
  return <Secret title={`Secret for ${webhook.name}`} value={secret} onClose={onClose}>
    {webhook.verify === 'signature'
      ? <p className="muted">In the sender’s webhook settings, use the address <code>{url}</code> and paste this as the secret.</p>
      : <><p className="muted">Tell Telegram where to send, with your bot token in place of TOKEN. It only accepts a public https address.</p>
        <pre>{`curl "https://api.telegram.org/botTOKEN/setWebhook" \\\n  -d url=${url} -d secret_token=${secret}`}</pre></>}
  </Secret>
}

function Form({ base, path, hook, failed, onClose, onSaved }) {
  const isNew = !hook.name
  const [name, setName] = useState(hook.name || '')
  const [verify, setVerify] = useState(hook.verify || 'signature')
  const [handler, setHandler] = useState(hook.handler || 'log')
  const [callback, setCallback] = useState(hook.callback_url || '')
  const [message, setMessage] = useState(hook.message || '')

  return <FormDialog title={isNew ? 'New webhook' : `Edit ${hook.name}`} failed={failed} onClose={onClose} onSubmit={async () => {
    const body = { handler, callback_url: handler === 'http_callback' ? callback : '', message: handler === 'telegram' ? message : '' }
    const answer = isNew
      ? await api(base, { method: 'POST', body: { name, verify, ...body } })
      : await api(`${base}/${hook.name}`, { method: 'PATCH', body: { ...body, ...(verify !== hook.verify ? { verify } : {}) } })
    await onSaved(answer.data)
  }}>
    {isNew && <label>Name
      <input value={name} onChange={e => setName(e.target.value.toLowerCase().replace(/\s+/g, '-'))} pattern="[a-z][a-z0-9\-]{1,39}" maxLength={40} required autoFocus />
      <small className="muted">It becomes part of the address and is shared across projects.</small>
    </label>}
    <label>How the sender proves itself
      <select value={verify} onChange={e => setVerify(e.target.value)}>
        {Object.entries(ways).filter(([id]) => id !== 'none' || hook.verify === 'none').map(([id, text]) => <option key={id} value={id}>{text}</option>)}
      </select>
    </label>
    <HandlerFields handler={handler} setHandler={setHandler} callback={callback} setCallback={setCallback} message={message} setMessage={setMessage} context={{ path, name, failed }} />
  </FormDialog>
}
