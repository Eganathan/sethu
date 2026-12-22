import { useState } from 'react'
import useCopy from '../../components/useCopy.js'
import IconButton from '../../components/IconButton.jsx'
import { api } from '../../api.js'
import Button from '../../components/Button.jsx'
import Confirm from '../../components/Confirm.jsx'
import FormDialog from '../../components/FormDialog.jsx'
import Secret from '../../components/Secret.jsx'
import HandlerFields from './HandlerFields.jsx'
import { presets } from './presets.js'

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
        <span className="muted">{ways[h.verify]} → {h.handler === 'log' ? 'record' : h.handler === 'telegram' ? 'Telegram' : h.handler === 'script' ? `runs ${h.script}` : h.callback_url}</span>
        {h.only_field && <span className="muted">only when {h.only_field}{h.only_value ? ` is ${h.only_value}` : ' is there'}</span>}
        {!h.ready && <span className="warn">No secret: every delivery is refused.</span>}
        {h.verify === 'none' && <span className="warn">Unprotected.</span>}
        <span className="actions end">
          {h.verify !== 'address' && <CopyIcon text={window.location.origin + h.path} label="Copy address" of={h.name} />}
          <IconButton icon="edit" label="Edit" of={h.name} onClick={() => setEditing(h)} />
          {h.verify !== 'none' && <IconButton icon="key" label="New secret" of={h.name} onClick={() => setRenewing(h.name)} />}
          <IconButton icon="trash" danger label="Delete" of={h.name} onClick={() => setDeleting(h.name)} />
        </span>
        <LastDelivery path={path} name={h.name} failed={failed} />
      </li>)}
    </ul>

    {editing && <Form base={base} path={path} hook={editing} failed={failed} onClose={() => setEditing(null)}
      onSaved={async (data, steps) => { await reload(); setEditing(null); if (data.secret) setShown({ ...data, steps }) }} />}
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

function CopyIcon({ text, label, of }) {
  const [copied, copy] = useCopy(text)
  return <IconButton icon="link" label={copied ? 'Copied' : label} of={of} onClick={copy} />
}

function LastDelivery({ path, name, failed }) {
  const [body, setBody] = useState(null)
  return <details onToggle={async e => {
    if (!e.target.open) return
    try {
      const { data } = await api(`${path}/preview`, { method: 'POST', body: { name, message: '' } })
      setBody(data.payload || 'Nothing has arrived yet.')
    } catch (failure) {
      setBody(failed(failure))
    }
  }}>
    <summary>Last delivery</summary>
    <pre>{body ?? 'Loading…'}</pre>
  </details>
}

function Revealed({ data: { webhook, secret, steps }, onClose }) {
  const url = window.location.origin + webhook.path
  if (webhook.verify === 'address') {
    return <Secret title="Your secret address" value={url} onClose={onClose}>
      <p className="muted">Give this whole address to the sender. Anyone who has it can use it.</p>
    </Secret>
  }
  return <Secret title={`Secret for ${webhook.name}`} value={secret} onClose={onClose}>
    {steps && <ol>{steps.map(s => <li key={s}>{s}</li>)}<li>Address: <code>{url}</code></li></ol>}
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
  const [preset, setPreset] = useState('')
  const [chat, setChat] = useState(hook.chat || '')
  const [script, setScript] = useState({ script: hook.script || '', send_output: !!hook.send_output })
  const [only, setOnly] = useState({ only_field: hook.only_field || '', only_value: hook.only_value || '' })

  function start(id) {
    setPreset(id)
    const p = presets.find(x => x.id === id)
    if (!p?.name) return
    setName(p.name); setVerify(p.verify); setHandler('telegram'); setMessage(p.message)
    setOnly({ only_field: p.only_field, only_value: p.only_value })
  }

  return <FormDialog title={isNew ? 'New webhook' : `Edit ${hook.name}`} failed={failed} onClose={onClose} onSubmit={async () => {
    const body = { handler, chat: chat.trim(), callback_url: handler === 'http_callback' ? callback : '', message: handler === 'telegram' || handler === 'script' ? message : '', ...(handler === 'script' ? script : { script: '', send_output: false }), ...only }
    const answer = isNew
      ? await api(base, { method: 'POST', body: { name, verify, ...body } })
      : await api(`${base}/${hook.name}`, { method: 'PATCH', body: { ...body, ...(verify !== hook.verify ? { verify } : {}) } })
    await onSaved(answer.data, presets.find(x => x.id === preset)?.steps)
  }}>
    {isNew && <label>Start from
      <select value={preset} onChange={e => start(e.target.value)}>{presets.map(p => <option key={p.id} value={p.id}>{p.label}</option>)}</select>
    </label>}
    {isNew && <label>Name
      <input value={name} onChange={e => setName(e.target.value.toLowerCase().replace(/\s+/g, '-'))} pattern="[a-z][a-z0-9\-]{1,39}" maxLength={40} required autoFocus />
      <small className="muted">It becomes part of the address and is shared across projects.</small>
    </label>}
    <label>How the sender proves itself
      <select value={verify} onChange={e => setVerify(e.target.value)}>
        {Object.entries(ways).filter(([id]) => id !== 'none' || hook.verify === 'none').map(([id, text]) => <option key={id} value={id}>{text}</option>)}
      </select>
    </label>
    <HandlerFields handler={handler} setHandler={setHandler} callback={callback} setCallback={setCallback} message={message} setMessage={setMessage} context={{ path, name, failed }} script={script} setScript={setScript} chat={chat} setChat={setChat} />
    <fieldset>
      <legend>Act only when (optional)</legend>
      <label>Field in what arrives<input value={only.only_field} onChange={e => setOnly({ ...only, only_field: e.target.value })} placeholder="action" /></label>
      <label>Is (empty: just has to be there)<input value={only.only_value} onChange={e => setOnly({ ...only, only_value: e.target.value })} placeholder="published" /></label>
    </fieldset>
  </FormDialog>
}
