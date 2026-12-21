import { useEffect, useState } from 'react'
import { api } from '../api.js'
import Button from '../components/Button.jsx'
import Dialog, { DialogActions } from '../components/Dialog.jsx'

export default function Projects({ failed }) {
  const [list, setList] = useState(null)
  const [error, setError] = useState('')
  const [adding, setAdding] = useState(false)

  useEffect(() => {
    api('/projects').then(r => setList(r.data)).catch(f => setError(failed(f)))
  }, [failed])

  return <>
    <div className="head">
      <h1>Projects</h1>
      <Button variant="primary" onClick={() => setAdding(true)}>New project</Button>
    </div>
    {error && <p className="alert" role="alert">{error}</p>}
    {!list && !error && <p className="muted" role="status">Loading…</p>}
    {list?.length === 0 && <p className="card muted">No projects yet. A project holds its own webhooks, jobs, data and keys.</p>}
    <ul className="grid">
      {list?.map(p => <li key={p.name}>
        <a className="card link" href={`#/projects/${p.name}`}>
          <strong>{p.name}</strong>
          <span className="muted">{p.description || 'No description'}</span>
        </a>
      </li>)}
    </ul>
    {adding && <NewProject failed={failed} onClose={() => setAdding(false)} />}
  </>
}

function NewProject({ failed, onClose }) {
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(event) {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      await api('/projects', { method: 'POST', body: { name, description } })
      window.location.hash = `#/projects/${name}`
    } catch (failure) {
      setError(failed(failure))
      setBusy(false)
    }
  }

  return <Dialog title="New project" onDismiss={onClose} busy={busy}>
    <form onSubmit={submit}>
      <label>Name
        <input value={name} onChange={e => setName(e.target.value.toLowerCase().replace(/\s+/g, '-'))}
          pattern="[a-z][a-z0-9\-]{1,39}" maxLength={40} required autoFocus />
        <small className="muted">Small letters, digits and -, starting with a letter. It cannot be changed later.</small>
      </label>
      <label>Description (optional)
        <input value={description} onChange={e => setDescription(e.target.value)} maxLength={240} />
      </label>
      {error && <p className="alert" role="alert">{error}</p>}
      <DialogActions>
        <Button disabled={busy} onClick={onClose}>Cancel</Button>
        <Button type="submit" variant="primary" disabled={busy}>{busy ? 'Creating…' : 'Create'}</Button>
      </DialogActions>
    </form>
  </Dialog>
}
