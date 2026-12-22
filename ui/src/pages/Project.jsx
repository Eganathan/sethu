import { useState } from 'react'
import IconButton from '../components/IconButton.jsx'
import { api } from '../api.js'
import Button from '../components/Button.jsx'
import Confirm from '../components/Confirm.jsx'
import FormDialog from '../components/FormDialog.jsx'
import useLoad from '../components/useLoad.js'
import Activity from './project/Activity.jsx'
import Webhooks from './project/Webhooks.jsx'
import Jobs from './project/Jobs.jsx'
import Store from './project/Store.jsx'
import Keys from './project/Keys.jsx'
import Tables from './project/Tables.jsx'
import ApiDocs from './project/ApiDocs.jsx'

const tabs = [['activity', 'Activity'], ['tables', 'Tables'], ['store', 'Store'], ['webhooks', 'Webhooks'], ['cron', 'Cron jobs'], ['keys', 'Keys'], ['api', 'API']]

export default function Project({ name, tab, sub, view, failed }) {
  const path = `/projects/${encodeURIComponent(name)}`
  const { data: detail, error, reload } = useLoad(path, failed)
  const [dialog, setDialog] = useState('')

  if (error) return <p className="alert" role="alert">{error}</p>
  if (!detail) return <p className="muted" role="status">Loading…</p>
  const shared = { path, project: name, failed, reload }

  return <>
    <div className="head">
      <div>
        <h1>{detail.project.name}</h1>
        {detail.project.description && <p className="muted">{detail.project.description}</p>}
      </div>
      <IconButton icon="edit" label="Edit" of="project" onClick={() => setDialog('edit')} />
    </div>
    <nav className="tabs" aria-label="Project sections">
      {tabs.map(([id, label]) => <a key={id} href={`#/projects/${name}/${id}`} aria-current={tab === id ? 'page' : undefined}>{label}</a>)}
    </nav>
    {tab === 'activity' && <Activity {...shared} counts={detail.events} />}
    {tab === 'webhooks' && <Webhooks {...shared} hooks={detail.webhooks} />}
    {tab === 'cron' && <Jobs {...shared} jobs={detail.jobs} />}
    {tab === 'store' && <Store {...shared} collection={sub} />}
    {tab === 'keys' && <Keys {...shared} signing={detail.signing} />}
    {tab === 'tables' && <Tables {...shared} table={sub} view={view} />}
    {tab === 'api' && <ApiDocs {...shared} />}
    {dialog === 'edit' && <Edit {...shared} current={detail.project} onClose={() => setDialog('')} onDelete={() => setDialog('delete')} />}
    {dialog === 'delete' && <Delete {...shared} onClose={() => setDialog('')} />}
  </>
}

function Edit({ path, current, failed, reload, onClose, onDelete }) {
  const [value, setValue] = useState(current.description || '')
  const [chat, setChat] = useState(current.telegram_chat || '')
  const [note, setNote] = useState('')
  return <FormDialog title="Edit project" failed={failed} onClose={onClose} onSubmit={async () => {
    await api(path, { method: 'PATCH', body: { description: value, telegram_chat: chat } })
    await reload()
    onClose()
  }}>
    <label>Description<input value={value} onChange={e => setValue(e.target.value)} maxLength={240} autoFocus /></label>
    <label>Telegram chat or topic (optional)
      <input value={chat} onChange={e => setChat(e.target.value)} placeholder="-1001234567890:45" />
      <small className="muted">Empty uses the one in Settings. For a topic, copy a message link from it: t.me/c/<b>1234567890</b>/<b>45</b>/… is <code>-1001234567890:45</code>.</small>
    </label>
    {current.telegram_chat && <Button onClick={async () => {
      setNote('Sending…')
      try {
        await api(`${path}/telegram/test`, { method: 'POST' })
        setNote('Sent to the saved chat.')
      } catch (failure) {
        setNote(failed(failure))
      }
    }}>Send a test message</Button>}
    <p role="status">{note}</p>
    <Button variant="danger" onClick={onDelete}>Delete project</Button>
  </FormDialog>
}

function Delete({ path, project, failed, onClose }) {
  const [typed, setTyped] = useState('')
  return <Confirm title={`Delete ${project}?`} failed={failed} disabled={typed !== project} onCancel={onClose} onConfirm={async () => {
    await api(`${path}?confirm=${encodeURIComponent(project)}`, { method: 'DELETE' })
    window.location.hash = '#/'
  }}>
    <p>Its tables, webhooks, cron jobs, keys, stored items and events are all deleted. This cannot be undone.</p>
    <label>Type <code>{project}</code> to confirm<input value={typed} onChange={e => setTyped(e.target.value)} /></label>
  </Confirm>
}
