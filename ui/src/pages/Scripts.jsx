import { useState } from 'react'
import IconButton from '../components/IconButton.jsx'
import { api } from '../api.js'
import Button from '../components/Button.jsx'
import Confirm from '../components/Confirm.jsx'
import FormDialog from '../components/FormDialog.jsx'
import useLoad from '../components/useLoad.js'

const starter = '#!/bin/sh\n# What arrives from a webhook is on standard input.\ndf -h /\n'

// Scripts on the server: test them, and edit them if the server allows it.
export default function Scripts({ failed }) {
  const { data, error, reload } = useLoad('/scripts', failed)
  const [results, setResults] = useState({})
  const [editing, setEditing] = useState(null)
  const [deleting, setDeleting] = useState('')
  const [note, setNote] = useState('')
  if (error) return <p className="alert" role="alert">{error}</p>
  if (!data) return <p className="muted" role="status">Loading…</p>

  async function test(name) {
    setResults(all => ({ ...all, [name]: { output: 'Running…' } }))
    try {
      const answer = await api(`/scripts/${name}/run`, { method: 'POST' })
      setResults(all => ({ ...all, [name]: answer.data }))
    } catch (failure) {
      setResults(all => ({ ...all, [name]: { error: failed(failure) } }))
    }
  }

  async function edit(name) {
    try {
      const answer = await api(`/scripts/${name}`)
      setEditing({ name, content: answer.data.content })
    } catch (failure) {
      setNote(failed(failure))
    }
  }

  return <>
    <div className="head">
      <h1>Scripts</h1>
      {data.editing && <Button variant="primary" onClick={() => setEditing({ name: '', content: starter })}>New script</Button>}
    </div>
    <section className="card">
      <p className="muted">Executable files in <code>{data.folder}</code> on the server. Choose one on a cron job or a webhook.</p>
      {!data.editing && <p className="muted">To add one, save it there and <code>chmod +x</code> it. Writing them here is off; turn it on with <code>"allow_script_editing": true</code> in the server’s config.</p>}
      {data.editing && <p className="warn">Writing from the browser is on: anyone with your owner key can run commands on this server.</p>}
    </section>
    <p role="status">{note}</p>
    {!data.scripts.length && <p className="card muted">No scripts yet.</p>}
    <ul className="list">
      {data.scripts.map(s => <li className="card" key={s.name}>
        <strong>{s.name}</strong>
        <span className="muted">{s.used_by.length ? `used by ${s.used_by.join(', ')}` : 'not used'}</span>
        <span className="actions end">
          <IconButton icon="run" label="Test" of={s.name} onClick={() => test(s.name)} />
          {data.editing && <IconButton icon="edit" label="Edit" of={s.name} onClick={() => edit(s.name)} />}
          {data.editing && !s.used_by.length && <IconButton icon="trash" danger label="Delete" of={s.name} onClick={() => setDeleting(s.name)} />}
        </span>
        {results[s.name] && <div className="result" role="status">
          {results[s.name].error && <span className="warn">{results[s.name].error}</span>}
          <pre>{results[s.name].output || '(printed nothing)'}</pre>
        </div>}
      </li>)}
    </ul>
    {editing && <Editor script={editing} failed={failed} onClose={() => setEditing(null)} onSaved={async () => { await reload(); setEditing(null) }} />}
    {deleting && <Confirm title={`Delete ${deleting}?`} failed={failed} onCancel={() => setDeleting('')} onConfirm={async () => {
      await api(`/scripts/${deleting}`, { method: 'DELETE' })
      await reload()
      setDeleting('')
    }}><p>The file is removed from the server.</p></Confirm>}
  </>
}

function Editor({ script, failed, onClose, onSaved }) {
  const [name, setName] = useState(script.name)
  const [content, setContent] = useState(script.content)
  return <FormDialog title={script.name ? `Edit ${script.name}` : 'New script'} failed={failed} onClose={onClose} onSubmit={async () => {
    await api(`/scripts/${encodeURIComponent(name)}`, { method: 'PUT', body: { content } })
    await onSaved()
  }}>
    {!script.name && <label>Name<input value={name} onChange={e => setName(e.target.value)} pattern="[A-Za-z0-9][A-Za-z0-9._\-]{0,63}" required autoFocus /></label>}
    <label>Script<textarea rows={14} value={content} onChange={e => setContent(e.target.value)} spellCheck={false} required /></label>
  </FormDialog>
}
