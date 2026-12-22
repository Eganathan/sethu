import { useState } from 'react'
import Button from './Button.jsx'

// What is saved is shown as words, with Edit beside it. Fields appear only to
// change it, or while nothing is saved yet. The form gets done(message), and
// starts afresh each time, so Cancel leaves nothing behind.
export default function Saved({ title, about, rows, ready = true, actions, status, children }) {
  const [editing, setEditing] = useState(false)
  const [note, setNote] = useState('')
  const open = editing || !ready
  const done = message => { setEditing(false); setNote(message) }

  return <section className="card" aria-label={title}>
    <div className="head">
      <h2>{title}</h2>
      {!open && <Button onClick={() => { setNote(''); setEditing(true) }}>Edit</Button>}
      {editing && ready && <Button variant="text" onClick={() => setEditing(false)}>Cancel</Button>}
    </div>
    {about && <p className="muted">{about}</p>}
    {open ? children(done) : <>
      <dl className="saved">{rows.map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{value || <span className="muted">Not set</span>}</dd></div>)}</dl>
      {actions && <div className="actions">{actions}</div>}
    </>}
    {(note || status) && <p role="status">{note} {status}</p>}
  </section>
}
