import { useState } from 'react'
import { api } from '../../api.js'
import Button from '../../components/Button.jsx'
import Confirm from '../../components/Confirm.jsx'
import Dialog, { DialogActions } from '../../components/Dialog.jsx'
import IconButton from '../../components/IconButton.jsx'

const at = '/announce/templates'
const remove = name => api(`${at}?name=${encodeURIComponent(name)}`, { method: 'DELETE' })

// The saved wording, one row each.
export default function Templates({ list, reload, failed, onUse, onEdit }) {
  const [doomed, setDoomed] = useState('')
  return <section className="card" aria-label="Templates">
    <div className="head">
      <h2>Templates</h2>
      <Button onClick={() => onEdit({ name: '', text: '' })}>New template</Button>
    </div>
    {!list.length && <p className="muted">Save wording you use often, such as a release note.</p>}
    <ul className="templates">
      {list.map(t => <li key={t.name}>
        <div><strong>{t.name}</strong><p className="muted">{t.text}</p></div>
        <div className="actions">
          <Button onClick={() => onUse(t.text)} aria-label={`Use ${t.name}`}>Use</Button>
          <IconButton icon="edit" label="Edit" of={t.name} onClick={() => onEdit({ ...t, was: t.name })} />
          <IconButton icon="trash" danger label="Delete" of={t.name} onClick={() => setDoomed(t.name)} />
        </div>
      </li>)}
    </ul>
    {doomed && <Confirm title={`Delete “${doomed}”?`} failed={failed} onCancel={() => setDoomed('')} onConfirm={async () => {
      await remove(doomed)
      await reload()
      setDoomed('')
    }}><p>Posts already sent are not affected.</p></Confirm>}
  </section>
}

// TemplateDialog adds a template, or changes one.
export function TemplateDialog({ start, list, reload, failed, onClose }) {
  const [name, setName] = useState(start.name)
  const [text, setText] = useState(start.text)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const wanted = name.trim()
  const replaces = wanted !== start.was && list.some(t => t.name === wanted)

  async function save() {
    setBusy(true)
    setError('')
    try {
      await api(at, { method: 'POST', body: { name: wanted, text } })
      if (start.was && start.was !== wanted) await remove(start.was) // renamed
      await reload()
      onClose()
    } catch (failure) {
      setError(failed(failure))
      setBusy(false)
    }
  }

  return <Dialog title={start.was ? 'Edit template' : 'New template'} onDismiss={onClose} busy={busy}
    actions={<DialogActions>
      <Button onClick={onClose} disabled={busy}>Cancel</Button>
      <Button variant="primary" disabled={busy || !wanted || !text.trim()} onClick={save}>Save template</Button>
    </DialogActions>}>
    <label>Name<input value={name} maxLength={40} onChange={e => setName(e.target.value)} autoFocus /></label>
    <label>Message<textarea rows={6} maxLength={3500} value={text} onChange={e => setText(e.target.value)} /></label>
    {replaces && <p className="warn">A template called “{wanted}” exists and will be replaced.</p>}
    {error && <p className="alert" role="alert">{error}</p>}
  </Dialog>
}
