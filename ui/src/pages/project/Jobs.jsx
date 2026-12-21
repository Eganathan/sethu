import { useEffect, useState } from 'react'
import { api } from '../../api.js'
import Button from '../../components/Button.jsx'
import Confirm from '../../components/Confirm.jsx'
import FormDialog from '../../components/FormDialog.jsx'
import HandlerFields from './HandlerFields.jsx'
import { when } from '../../util.js'

const examples = [
  ['*/15 * * * *', 'every 15 minutes'], ['0 * * * *', 'every hour'], ['0 9 * * *', 'every day at 09:00'],
  ['30 3 * * *', 'every day at 03:30'], ['0 9 * * 1-5', 'weekdays at 09:00'],
  ['0 0 * * 0', 'Sundays at midnight'], ['0 0 1 * *', 'the first of each month'],
]

export default function Jobs({ path, jobs, failed, reload }) {
  const [editing, setEditing] = useState(null)
  const [deleting, setDeleting] = useState('')
  const [message, setMessage] = useState('')
  const base = `${path}/jobs`

  async function act(request, done) {
    try {
      await request
      setMessage(done)
      await reload()
    } catch (failure) {
      setMessage(failed(failure))
    }
  }

  return <>
    <div className="head">
      <p className="muted">Work done on a schedule. Times in a schedule are UTC.</p>
      <Button variant="primary" onClick={() => setEditing({})}>New job</Button>
    </div>
    <p role="status">{message}</p>
    {!jobs.length && <p className="card muted">No cron jobs yet.</p>}
    <ul className="list">
      {jobs.map(j => <li className="card" key={j.id}>
        <strong>{j.id}</strong>
        <code>{j.schedule}</code>
        {j.paused ? <span className="warn">Paused</span> : <span className="muted">Next: {when(j.next_run_at)}</span>}
        <span className="muted">Last: {when(j.last_fired_at)}</span>
        <span className="actions end">
          <Button onClick={() => act(api(`/jobs/${j.id}/run`, { method: 'POST' }), `${j.id} is queued. See Activity.`)}>Run now</Button>
          <Button onClick={() => act(api(`${base}/${j.id}`, { method: 'PATCH', body: { paused: !j.paused } }), `${j.id} ${j.paused ? 'resumed' : 'paused'}.`)}>{j.paused ? 'Resume' : 'Pause'}</Button>
          <Button onClick={() => setEditing(j)}>Edit</Button>
          <Button variant="text" onClick={() => setDeleting(j.id)}>Delete</Button>
        </span>
      </li>)}
    </ul>
    {editing && <Form base={base} job={editing} failed={failed} onClose={() => setEditing(null)}
      onSaved={async () => { await reload(); setEditing(null); setMessage('') }} />}
    {deleting && <Confirm title={`Delete ${deleting}?`} failed={failed} onCancel={() => setDeleting('')} onConfirm={async () => {
      await api(`${base}/${deleting}`, { method: 'DELETE' })
      await reload()
      setDeleting('')
    }}><p>It will not run again. Its past events stay.</p></Confirm>}
  </>
}

function Form({ base, job, failed, onClose, onSaved }) {
  const isNew = !job.id
  const [id, setId] = useState(job.id || '')
  const [schedule, setSchedule] = useState(job.schedule || '0 9 * * *')
  const [missed, setMissed] = useState(job.missed_run || 'skip')
  const [handler, setHandler] = useState(job.handler || 'log')
  const [callback, setCallback] = useState(job.callback_url || '')
  const [message, setMessage] = useState(job.message || '')
  const [preview, setPreview] = useState({ next: [], error: '' })

  // Show when it would run before it is saved.
  useEffect(() => {
    const abort = new AbortController()
    const timer = setTimeout(() => api('/cron/preview', { method: 'POST', body: { schedule }, signal: abort.signal })
      .then(r => setPreview({ next: r.data.next, error: '' }))
      .catch(f => { if (f.name !== 'AbortError') setPreview({ next: [], error: failed(f) }) }), 300)
    return () => { clearTimeout(timer); abort.abort() }
  }, [schedule, failed])

  return <FormDialog title={isNew ? 'New cron job' : `Edit ${job.id}`} failed={failed} onClose={onClose} onSubmit={async () => {
    const body = { schedule, missed_run: missed, handler, callback_url: handler === 'http_callback' ? callback : '', message: handler === 'telegram' ? message : '' }
    await api(isNew ? base : `${base}/${job.id}`, { method: isNew ? 'POST' : 'PATCH', body: isNew ? { id, ...body } : body })
    await onSaved()
  }}>
    {isNew && <label>Name
      <input value={id} onChange={e => setId(e.target.value.toLowerCase().replace(/\s+/g, '-'))} pattern="[a-z][a-z0-9\-]{1,39}" maxLength={40} required autoFocus />
    </label>}
    <label>Schedule
      <input value={schedule} onChange={e => setSchedule(e.target.value)} required />
      <small className="muted">minute hour day month weekday, in UTC. <code>0 9 * * *</code> is 09:00 every day; <code>*/15 * * * *</code> every 15 minutes.</small>
    </label>
    <details>
      <summary>Schedule help</summary>
      <p className="muted">Five parts: minute (0–59), hour (0–23), day of month (1–31), month (1–12), weekday (0–7, 0 and 7 are Sunday).</p>
      <p className="muted"><code>*</code> every · <code>*/5</code> every fifth · <code>1-5</code> a range · <code>1,15</code> a list. If both day fields are set, either one is enough.</p>
      <ul className="examples">
        {examples.map(([expression, meaning]) => <li key={expression}>
          <Button variant="text" onClick={() => setSchedule(expression)}><code>{expression}</code></Button> <span className="muted">{meaning}</span>
        </li>)}
      </ul>
    </details>
    <div role="status">
      {preview.error && <p className="warn">{preview.error}</p>}
      {!!preview.next.length && <p className="muted">Next runs: {preview.next.map(when).join(' · ')}</p>}
    </div>
    <label>If the server was off at that time
      <select value={missed} onChange={e => setMissed(e.target.value)}>
        <option value="skip">Skip it</option>
        <option value="catch_up">Run once when it is back</option>
      </select>
    </label>
    <HandlerFields handler={handler} setHandler={setHandler} callback={callback} setCallback={setCallback} message={message} setMessage={setMessage} />
  </FormDialog>
}
