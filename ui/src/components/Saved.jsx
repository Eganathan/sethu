import { useEffect, useState } from 'react'
import Button from './Button.jsx'
import IconButton from './IconButton.jsx'

// What is saved is shown as words, with Edit beside it. Fields appear only to
// change it, or while nothing is saved yet. The form gets done(message), and
// starts afresh each time, so Cancel leaves nothing behind.
export default function Saved({ title, about, rows, ready = true, actions, status, children }) {
  const [editing, setEditing] = useState(false)
  const [note, setNote] = useState('')
  const open = editing || !ready
  const done = message => { setEditing(false); setNote(message) }
  // A confirmation is news for a moment, not part of the card.
  useEffect(() => {
    if (!note) return
    const timer = setTimeout(() => setNote(''), 5000)
    return () => clearTimeout(timer)
  }, [note])

  return <section className="card" aria-label={title}>
    <div className="head">
      <h2>{title}</h2>
      {!open && <div className="actions">
        <IconButton icon="edit" label="Edit" of={title} onClick={() => { setNote(''); setEditing(true) }} />
        {actions}
      </div>}
      {editing && ready && <Button variant="text" onClick={() => setEditing(false)}>Cancel</Button>}
    </div>
    {about && <p className="muted">{about}</p>}
    {open ? children(done) : <>
      <dl className="saved">{rows.map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{value || <span className="muted">Not set</span>}</dd></div>)}</dl>
    </>}
    {(note || status) && <p role="status">{note} {status}</p>}
  </section>
}
