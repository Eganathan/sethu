import { useCallback, useEffect, useState } from 'react'
import { api } from '../../api.js'
import IconButton from '../../components/IconButton.jsx'
import Button from '../../components/Button.jsx'
import Confirm from '../../components/Confirm.jsx'
import FormDialog from '../../components/FormDialog.jsx'

const shown = v => v === null || v === undefined ? '—' : typeof v === 'object' ? JSON.stringify(v) : String(v)

export default function Records({ project, table, latest, failed, reload }) {
  const base = `/v${latest.version}/${project}/${table.name}`
  const [rows, setRows] = useState(null)
  const [cursor, setCursor] = useState('')
  const [search, setSearch] = useState('')
  const [error, setError] = useState('')
  const [editing, setEditing] = useState(null)
  const [deleting, setDeleting] = useState('')
  const searchable = latest.fields.some(f => f.searchable)

  // api() prefixes /api/v1; table addresses carry their own version.
  const load = useCallback(async after => {
    try {
      const query = new URLSearchParams({ ...(search ? { search } : {}), ...(after ? { cursor: after } : {}) })
      const answer = await api(`${base}?${query}`, { root: '/api' })
      setRows(current => after ? [...current, ...answer.data] : answer.data)
      setCursor(answer.page.next_cursor || '')
      setError('')
    } catch (failure) {
      setError(failed(failure))
    }
  }, [base, search, failed])
  useEffect(() => { load() }, [load])
  const changed = async () => { await load(); reload() }

  return <>
    <div className="head">
      {searchable ? <input aria-label="Search" placeholder="Search…" value={search} onChange={e => setSearch(e.target.value)} /> : <span />}
      <div className="actions">
        <IconButton icon="replay" label="Refresh" onClick={changed} />
        <Button variant="primary" onClick={() => setEditing({})}>New row</Button>
      </div>
    </div>
    {error && <p className="alert" role="alert">{error}</p>}
    {rows?.length === 0 && <p className="card muted">No rows.</p>}
    {!!rows?.length && <div className="card scroll">
      <table>
        <thead><tr>{latest.fields.map(f => <th key={f.name}>{f.name}</th>)}<th className="right">Actions</th></tr></thead>
        <tbody>{rows.map(row => <tr key={row.id}>
          {latest.fields.map(f => <td key={f.name}>{shown(row[f.name])}</td>)}
          <td className="nowrap right">
            <IconButton icon="edit" label="Edit" onClick={() => setEditing(row)} />
            <IconButton icon="trash" danger label="Delete" onClick={() => setDeleting(row.id)} />
          </td>
        </tr>)}</tbody>
      </table>
    </div>}
    {cursor && <Button onClick={() => load(cursor)}>Load more</Button>}
    {editing && <Form base={base} row={editing} fields={latest.fields} failed={failed} onClose={() => setEditing(null)}
      onSaved={async () => { await changed(); setEditing(null) }} />}
    {deleting && <Confirm title="Delete this row?" failed={failed} onCancel={() => setDeleting('')} onConfirm={async () => {
      await api(`${base}/${deleting}`, { method: 'DELETE', root: '/api' })
      await changed()
      setDeleting('')
    }}><p>This cannot be undone.</p></Confirm>}
  </>
}

const text = (f, v) => v === null || v === undefined ? '' : f.type === 'json' ? JSON.stringify(v, null, 2) : String(v)

// An empty box means no value: left out of a new row, cleared on an old one.
function value(f, typed) {
  if (typed === '') return null
  if (f.type === 'boolean') return typed === 'true'
  if (f.type === 'integer') return Number(typed)
  if (f.type !== 'json') return typed
  try {
    return JSON.parse(typed)
  } catch {
    throw new Error(`${f.name} is not valid JSON.`)
  }
}

function Form({ base, row, fields, failed, onClose, onSaved }) {
  const isNew = !row.id
  const [values, setValues] = useState(() => Object.fromEntries(fields.map(f => [f.name, text(f, row[f.name])])))
  const set = (name, v) => setValues(all => ({ ...all, [name]: v }))

  return <FormDialog title={isNew ? 'New row' : 'Edit row'} failed={failed} onClose={onClose} onSubmit={async () => {
    const body = {}
    for (const f of fields) {
      if (!isNew && values[f.name] === text(f, row[f.name])) continue
      const v = value(f, values[f.name])
      if (!(isNew && v === null)) body[f.name] = v
    }
    try {
      await api(isNew ? base : `${base}/${row.id}`, { method: isNew ? 'POST' : 'PATCH', body, root: '/api' })
    } catch (failure) {
      const details = Object.entries(failure.details || {}).map(([k, v]) => `${k} ${v}`)
      if (details.length) throw new Error(details.join('; '))
      throw failure
    }
    await onSaved()
  }}>
    {fields.map(f => <label key={f.name}>{f.name}{f.required ? ' *' : ''}
      {f.type === 'choice' || f.type === 'boolean'
        ? <select value={values[f.name]} onChange={e => set(f.name, e.target.value)}>
          <option value="">—</option>
          {(f.type === 'boolean' ? ['true', 'false'] : f.choices).map(c => <option key={c}>{c}</option>)}
        </select>
        : f.type === 'json'
          ? <textarea rows={4} value={values[f.name]} onChange={e => set(f.name, e.target.value)} spellCheck={false} />
          : <input type={f.type === 'integer' ? 'number' : f.type === 'date' ? 'date' : 'text'} value={values[f.name]}
            placeholder={f.type === 'datetime' ? '2026-12-21T09:30:00Z' : ''} onChange={e => set(f.name, e.target.value)} />}
      <small className="muted">{f.type}</small>
    </label>)}
  </FormDialog>
}
