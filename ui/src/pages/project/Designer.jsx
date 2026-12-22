import { useState } from 'react'
import { api } from '../../api.js'
import Button from '../../components/Button.jsx'
import IconButton from '../../components/IconButton.jsx'
import Confirm from '../../components/Confirm.jsx'
import { when } from '../../util.js'
import { access } from './access.js'

const types = ['text', 'integer', 'decimal', 'boolean', 'date', 'datetime', 'email', 'choice', 'json']
const flags = [['required', 'Required'], ['unique', 'Unique'], ['filterable', 'Filter'], ['sortable', 'Sort'], ['searchable', 'Search']]

// The form keeps defaults and choices as typed text.
const toForm = f => ({ ...f, choices: (f.choices || []).join(', '), default: f.default === undefined ? '' : typeof f.default === 'string' ? f.default : JSON.stringify(f.default) })

function fromForm(f) {
  const out = { name: f.name, type: f.type }
  for (const [flag] of flags) if (f[flag]) out[flag] = true
  if (f.type === 'choice') out.choices = f.choices.split(',').map(c => c.trim()).filter(Boolean)
  if (f.type === 'text' && f.max_length) out.max_length = Number(f.max_length)
  if (f.default !== '') {
    try {
      out.default = ['integer', 'boolean', 'json'].includes(f.type) ? JSON.parse(f.default) : f.default
    } catch {
      throw new Error(`The default of ${f.name} is not a ${f.type} value.`)
    }
  }
  return out
}

export default function Designer({ address, table, latest, review, failed, reload }) {
  const [fields, setFields] = useState(() => table.draft.map(toForm))
  const [dirty, setDirty] = useState(false)
  const [message, setMessage] = useState('')
  const [publishing, setPublishing] = useState(false)
  const [retiring, setRetiring] = useState(0)

  const change = (i, patch) => { setFields(all => all.map((f, n) => n === i ? { ...f, ...patch } : f)); setDirty(true) }

  async function save(event) {
    event.preventDefault()
    setMessage('')
    try {
      await api(address, { method: 'PATCH', body: { fields: fields.map(fromForm) } })
      setDirty(false)
      setMessage('Draft saved. Nothing is live until you publish.')
      await reload()
    } catch (failure) {
      setMessage(failed(failure))
    }
  }

  async function setAccess(change, done) {
    setMessage('')
    try {
      await api(address, { method: 'PATCH', body: change })
      setMessage(done)
      await reload()
    } catch (failure) {
      setMessage(failed(failure))
    }
  }

  return <>
    <fieldset>
      <legend>Who can reach it (applies at once)</legend>
      {Object.entries(access).map(([id, a]) => <label className="check" key={id}>
        <input type="radio" name="access" checked={table.access === id} onChange={() => setAccess({ access: id }, `Access is now ${a.label.toLowerCase()}.`)} />
        <strong>{a.label}</strong> <span className={id === 'public' && table.access === id ? 'warn' : 'muted'}>{a.text}</span>
      </label>)}
      <label className="check">
        <input type="checkbox" checked={!!table.no_keys} onChange={e => setAccess({ no_keys: e.target.checked }, e.target.checked ? 'Project keys are now refused.' : 'Project keys work again.')} />
        <strong>Refuse API keys</strong> <span className="muted">Only signed-in people (and you) get in.</span>
      </label>
      {['personal', 'shared'].includes(table.access) && <p className="muted">Needs your Firebase project ID in <a href="#/settings">Settings</a>.</p>}
    </fieldset>

    <form onSubmit={save}>
      <ul className="list">
        {fields.map((f, i) => <li className="card field" key={i}>
          <label>Name<input value={f.name} onChange={e => change(i, { name: e.target.value.toLowerCase().replace(/\s+/g, '_') })} pattern="[a-z][a-z0-9_]{0,39}" required /></label>
          <label>Type<select value={f.type} onChange={e => change(i, { type: e.target.value })}>{types.map(t => <option key={t}>{t}</option>)}</select></label>
          <label>Default<input value={f.default} onChange={e => change(i, { default: e.target.value })} /></label>
          {f.type === 'choice' && <label>Choices, with commas<input value={f.choices} onChange={e => change(i, { choices: e.target.value })} required /></label>}
          {f.type === 'text' && <label>Longest<input type="number" min={1} max={65536} value={f.max_length || ''} onChange={e => change(i, { max_length: e.target.value })} placeholder="10000" /></label>}
          <span className="actions flags">
            {flags.filter(([flag]) => flag !== 'searchable' || ['text', 'email', 'choice'].includes(f.type)).filter(([flag]) => f.type !== 'json' || flag === 'required').map(([flag, label]) =>
              <label className="check" key={flag}><input type="checkbox" checked={!!f[flag]} onChange={e => change(i, { [flag]: e.target.checked })} />{label}</label>)}
          </span>
          <IconButton icon="trash" danger className="end" label="Remove field" onClick={() => { setFields(all => all.filter((_, n) => n !== i)); setDirty(true) }} />
        </li>)}
      </ul>
      <div className="head">
        <Button onClick={() => { setFields(all => [...all, { name: '', type: 'text', choices: '', default: '' }]); setDirty(true) }}>Add field</Button>
        <div className="actions">
          <Button type="submit" disabled={!dirty}>Save draft</Button>
          <Button variant="primary" disabled={dirty || !table.draft.length} onClick={() => setPublishing(true)}>Publish…</Button>
        </div>
      </div>
    </form>
    <p role="status">{message}</p>
    <p className="muted">Every row also has id, created_at, updated_at and revision.</p>

    {!!table.versions.length && <section className="card">
      <h2>Versions</h2>
      <ul>{[...table.versions].reverse().map(v => <li key={v.version}>
        v{v.version} · {when(v.published_at)} · {v.fields.map(f => f.name).join(', ')}{' '}
        {v.retired ? <span className="warn">retired</span>
          : v.version !== latest.version && <Button variant="text" onClick={() => setRetiring(v.version)}>Retire</Button>}
      </li>)}</ul>
    </section>}

    {publishing && <Confirm title={`Publish version ${review.version}?`} label="Publish" variant="primary" failed={failed}
      disabled={!!review.errors.length} onCancel={() => setPublishing(false)} onConfirm={async () => {
        await api(`${address}/publish`, { method: 'POST' })
        await reload()
        setPublishing(false)
        setMessage(`Version ${review.version} is live.`)
      }}>
      {!!review.changes.length && <ul>{review.changes.map(c => <li key={c}>{c}</li>)}</ul>}
      {review.warnings.map(w => <p className="muted" key={w}>Note: {w}</p>)}
      {review.errors.map(e => <p className="warn" key={e}>{e}</p>)}
      {!review.errors.length && <p className="muted">A published version never changes.</p>}
    </Confirm>}
    {retiring > 0 && <Confirm title={`Retire version ${retiring}?`} label="Retire" failed={failed} onCancel={() => setRetiring(0)} onConfirm={async () => {
      await api(`${address}/versions/${retiring}`, { method: 'DELETE' })
      await reload()
      setRetiring(0)
    }}><p>Apps still calling /api/v{retiring} are refused at once.</p></Confirm>}
  </>
}
