import { useCallback, useEffect, useState } from 'react'
import { api } from '../../api.js'
import IconButton from '../../components/IconButton.jsx'
import Button from '../../components/Button.jsx'
import Confirm from '../../components/Confirm.jsx'
import FormDialog from '../../components/FormDialog.jsx'
import useLoad from '../../components/useLoad.js'
import { bytes, when } from '../../util.js'

const lifetimes = [['0', 'Keep it'], ['600', '10 minutes'], ['3600', '1 hour'], ['86400', '1 day'], ['604800', '7 days'], ['custom', 'Other (seconds)']]

export default function Store({ path, project, collection, failed }) {
  const base = `${path}/store`
  const { data: collections, error, reload } = useLoad(base, failed)
  const [editing, setEditing] = useState(null) // an item, or {} for a new one
  const [changes, setChanges] = useState(0)
  const open = name => { window.location.hash = `#/projects/${project}/store${name ? '/' + name : ''}` }
  const changed = async () => { await reload(); setChanges(n => n + 1) }

  return <>
    <div className="head">
      <p className="muted">JSON items under a key, each with an optional expiry. No fields to define.</p>
      <Button variant="primary" onClick={() => setEditing({})}>New item</Button>
    </div>
    {error && <p className="alert" role="alert">{error}</p>}
    {collections?.length === 0 && <p className="card muted">Nothing stored yet.</p>}
    <ul className="chips">
      {collections?.map(c => <li key={c.name}>
        <a href={`#/projects/${project}/store/${c.name}`} aria-current={collection === c.name ? 'page' : undefined}>{c.name} <span className="muted">{c.items} · {bytes(c.bytes)}</span></a>
      </li>)}
    </ul>
    {collection && <Items key={`${collection}-${changes}`} base={base} collection={collection} failed={failed}
      onEdit={setEditing} onChanged={reload} onGone={async () => { open(''); await changed() }} />}
    <details>
      <summary>Use it from an app</summary>
      <pre>{`# Create a key with store.read and store.write on the Keys tab.
curl -X PUT ${window.location.origin}/api/v1${base}/sessions/user-1 \\
  -H "X-API-Key: $KEY" -d '{"value":{"name":"A"},"ttl":600}'

curl ${window.location.origin}/api/v1${base}/sessions/user-1 -H "X-API-Key: $KEY"`}</pre>
    </details>
    {editing && <Form base={base} item={editing} collection={collection} failed={failed} onClose={() => setEditing(null)}
      onSaved={async name => { setEditing(null); await changed(); open(name) }} />}
  </>
}

function Items({ base, collection, failed, onEdit, onChanged, onGone }) {
  const [prefix, setPrefix] = useState('')
  const [items, setItems] = useState(null)
  const [cursor, setCursor] = useState('')
  const [error, setError] = useState('')
  const [deleting, setDeleting] = useState(null) // a key, or '' for the whole collection

  const load = useCallback(async after => {
    try {
      const query = new URLSearchParams({ ...(prefix ? { prefix } : {}), ...(after ? { cursor: after } : {}) })
      const answer = await api(`${base}/${collection}?${query}`)
      setItems(current => after ? [...current, ...answer.data] : answer.data)
      setCursor(answer.page.next_cursor || '')
      setError('')
    } catch (failure) {
      setError(failed(failure))
    }
  }, [base, collection, prefix, failed])
  useEffect(() => { load() }, [load])

  return <>
    <div className="head">
      <input aria-label="Keys starting with" placeholder="Keys starting with…" value={prefix} onChange={e => setPrefix(e.target.value)} />
      <div className="actions">
        <IconButton icon="replay" label="Refresh" onClick={() => { load(); onChanged() }} />
        <IconButton icon="trash" danger label="Delete collection" onClick={() => setDeleting('')} />
      </div>
    </div>
    {error && <p className="alert" role="alert">{error}</p>}
    <ul className="list">
      {items?.map(it => <li className="card" key={it.key}>
        <strong>{it.key}</strong>
        <span className="muted">{it.expires_at ? `expires ${when(it.expires_at)}` : 'kept'}</span>
        <span className="actions end">
          <IconButton icon="edit" label="Edit" of={it.key} onClick={() => onEdit(it)} />
          <IconButton icon="trash" danger label="Delete" of={it.key} onClick={() => setDeleting(it.key)} />
        </span>
        <details><summary>Value</summary><pre>{JSON.stringify(it.value, null, 2)}</pre></details>
      </li>)}
    </ul>
    {cursor && <Button onClick={() => load(cursor)}>Load more</Button>}
    {deleting !== null && <Confirm title={deleting ? `Delete ${deleting}?` : `Delete the collection ${collection}?`} failed={failed}
      onCancel={() => setDeleting(null)} onConfirm={async () => {
        await api(`${base}/${collection}${deleting ? '/' + encodeURIComponent(deleting) : ''}`, { method: 'DELETE' })
        const whole = !deleting
        setDeleting(null)
        if (whole) return onGone()
        await load()
        onChanged()
      }}><p>This cannot be undone.</p></Confirm>}
  </>
}

function Form({ base, item, collection, failed, onClose, onSaved }) {
  const isNew = !item.key
  const left = item.expires_at ? Math.max(1, Math.round((new Date(item.expires_at) - Date.now()) / 1000)) : 0
  const [name, setName] = useState(collection || '')
  const [key, setKey] = useState(item.key || '')
  const [value, setValue] = useState(isNew ? '{\n  \n}' : JSON.stringify(item.value, null, 2))
  const [ttl, setTtl] = useState(left ? 'custom' : '0')
  const [seconds, setSeconds] = useState(left || 60)

  return <FormDialog title={isNew ? 'New item' : `Edit ${item.key}`} failed={failed} onClose={onClose} onSubmit={async () => {
    let parsed
    try {
      parsed = JSON.parse(value)
    } catch {
      throw new Error('The value is not valid JSON. Text needs "quotes".')
    }
    const life = Number(ttl === 'custom' ? seconds : ttl)
    await api(`${base}/${encodeURIComponent(name)}/${encodeURIComponent(key)}`, { method: 'PUT', body: { value: parsed, ...(life ? { ttl: life } : {}) } })
    await onSaved(name)
  }}>
    {isNew && <>
      <label>Collection<input value={name} onChange={e => setName(e.target.value.toLowerCase())} pattern="[a-z][a-z0-9_\-]{0,39}" required autoFocus /></label>
      <label>Key<input value={key} onChange={e => setKey(e.target.value)} pattern="[A-Za-z0-9._:@\-]{1,200}" required /></label>
    </>}
    <label>Value (JSON)<textarea value={value} onChange={e => setValue(e.target.value)} rows={8} spellCheck={false} required /></label>
    <label>Expires after
      <select value={ttl} onChange={e => setTtl(e.target.value)}>
        {lifetimes.map(([id, text]) => <option key={id} value={id}>{text}</option>)}
      </select>
    </label>
    {ttl === 'custom' && <label>Seconds from now<input type="number" min={1} value={seconds} onChange={e => setSeconds(e.target.value)} required /></label>}
  </FormDialog>
}
