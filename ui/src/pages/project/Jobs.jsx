import { useEffect, useState } from 'react'
import { api } from '../../api.js'
import IconButton from '../../components/IconButton.jsx'
import Button from '../../components/Button.jsx'
import Confirm from '../../components/Confirm.jsx'
import FormDialog from '../../components/FormDialog.jsx'
import HandlerFields from './HandlerFields.jsx'
import useLoad from '../../components/useLoad.js'
import { when } from '../../util.js'
import { days, describe, read, write, zones } from '../../schedule.js'

const examples = [
  ['*/15 * * * *', 'every 15 minutes'], ['0 * * * *', 'every hour'], ['0 9 * * 1-5', 'weekdays at 09:00'],
  ['0 9,18 * * *', 'at 09:00 and 18:00'], ['0 0 1 */3 *', 'every three months'],
]
const wait = ms => new Promise(done => setTimeout(done, ms))

export default function Jobs({ path, project, jobs, failed, reload }) {
  const [editing, setEditing] = useState(null)
  const [deleting, setDeleting] = useState('')
  const [results, setResults] = useState({})
  const [message, setMessage] = useState('')
  const base = `${path}/jobs`
  const show = (id, text) => setResults(all => ({ ...all, [id]: text }))

  // Run now, then wait for the outcome and show it here.
  async function run(id) {
    show(id, { status: 'running' })
    try {
      const { data } = await api(`/jobs/${id}/run`, { method: 'POST' })
      for (let i = 0; i < 40; i++) {
        await wait(500)
        const { data: event } = await api(`/events/${data.id}`)
        show(id, event)
        if (event.status === 'done' || event.status === 'dead' || event.last_error) break
      }
      await reload()
    } catch (failure) {
      show(id, { status: 'dead', last_error: failed(failure) })
    }
  }

  async function pause(job) {
    try {
      await api(`${base}/${job.id}`, { method: 'PATCH', body: { paused: !job.paused } })
      await reload()
    } catch (failure) {
      setMessage(failed(failure))
    }
  }

  return <>
    <div className="head">
      <p className="muted">Work done on a schedule.</p>
      <Button variant="primary" onClick={() => setEditing({})}>New job</Button>
    </div>
    <p role="status">{message}</p>
    {!jobs.length && <p className="card muted">No cron jobs yet.</p>}
    <ul className="list">
      {jobs.map(j => <li className="card" key={j.id}>
        <strong>{j.id}</strong>
        <span>{describe(j.schedule, j.timezone)}</span>
        {j.handler === 'report' && <span className="muted">status report</span>}
        {j.handler === 'check' && <span className="muted">checks {j.callback_url}</span>}
        {j.handler === 'script' && <span className="muted">runs {j.script}</span>}
        {j.paused ? <span className="warn">Paused</span> : <span className="muted">Next: {when(j.next_run_at)}</span>}
        <span className="muted">Last: {when(j.last_fired_at)}</span>
        <span className="actions end">
          <IconButton icon="run" label="Run now" of={j.id} onClick={() => run(j.id)} />
          <IconButton icon={j.paused ? 'play' : 'pause'} label={j.paused ? 'Resume' : 'Pause'} of={j.id} onClick={() => pause(j)} />
          <IconButton icon="edit" label="Edit" of={j.id} onClick={() => setEditing(j)} />
          <IconButton icon="duplicate" label="Duplicate" of={j.id} onClick={() => setEditing({ ...j, id: '' })} />
          <IconButton icon="trash" danger label="Delete" of={j.id} onClick={() => setDeleting(j.id)} />
        </span>
        {results[j.id] && <Result event={results[j.id]} />}
      </li>)}
    </ul>
    {editing && <Form base={base} path={path} job={editing} failed={failed} onClose={() => setEditing(null)}
      onSaved={async () => { await reload(); setEditing(null); setMessage('') }} />}
    {deleting && <DeleteJob base={base} job={jobs.find(j => j.id === deleting)} project={project} failed={failed}
      onClose={() => setDeleting('')} onDone={async () => { await reload(); setDeleting('') }} />}
  </>
}

// A script is offered for deletion only when nothing else uses it and the
// server lets the browser write scripts.
function DeleteJob({ base, job, project, failed, onClose, onDone }) {
  const { data } = useLoad('/scripts', failed)
  const [also, setAlso] = useState(false)
  const users = data?.scripts.find(s => s.name === job?.script)?.used_by || []
  const offer = job?.handler === 'script' && data?.editing && users.length === 1 && users[0] === `${project} / ${job.id}`

  return <Confirm title={`Delete ${job?.id}?`} failed={failed} onCancel={onClose} onConfirm={async () => {
    await api(`${base}/${job.id}`, { method: 'DELETE' })
    if (also) await api(`/scripts/${job.script}`, { method: 'DELETE' })
    await onDone()
  }}>
    <p>It will not run again. Its past events stay.</p>
    {offer && <label className="check"><input type="checkbox" checked={also} onChange={e => setAlso(e.target.checked)} /> Also delete the script {job.script}</label>}
  </Confirm>
}

function Result({ event }) {
  const word = event.status === 'done' ? 'Ran' : event.status === 'dead' ? 'Failed' : event.last_error ? 'Failed, will try again' : 'Running…'
  return <div className="result" role="status">
    <span className={event.status === 'done' ? 'ok' : event.last_error || event.status === 'dead' ? 'warn' : 'muted'}>{word}</span>
    {event.last_error && <span className="warn"> {event.last_error}</span>}
    {event.output && <pre>{event.output}</pre>}
  </div>
}

function Form({ base, path, job, failed, onClose, onSaved }) {
  const isNew = !job.id
  const [id, setId] = useState(job.id || '')
  const [when_, setWhen] = useState(() => job.schedule ? read(job.schedule) : { ...read('0 9 * * *') })
  const [custom, setCustom] = useState(job.schedule || '0 9 * * *')
  const [zone, setZone] = useState(job.timezone ?? null) // null: the server's
  const [missed, setMissed] = useState(job.missed_run || 'skip')
  const [handler, setHandler] = useState(job.handler || 'log')
  const [callback, setCallback] = useState(job.callback_url || '')
  const [message, setMessage] = useState(job.message || '')
  const [period, setPeriod] = useState(job.period || 'day')
  const [chat, setChat] = useState(job.chat || '')
  const [script, setScript] = useState({ script: job.script || '', send_output: !!job.send_output })
  const [check, setCheck] = useState({ expect: job.expect || '', max_seconds: job.max_seconds || 0 })
  const [preview, setPreview] = useState({ next: [], error: '' })
  const schedule = when_.kind === 'custom' ? custom : write(when_)
  const change = patch => setWhen(w => ({ ...w, ...patch }))

  useEffect(() => {
    // Only fills a zone nobody has picked yet: the answer may arrive late.
    const fill = value => setZone(chosen => chosen === null ? value : chosen)
    if (zone === null) api('/system').then(r => fill(r.data.settings.timezone)).catch(() => fill(''))
  }, [zone])

  // Show when it would run before it is saved.
  useEffect(() => {
    if (zone === null) return
    const abort = new AbortController()
    const timer = setTimeout(() => api('/cron/preview', { method: 'POST', body: { schedule, timezone: zone }, signal: abort.signal })
      .then(r => setPreview({ next: r.data.next, error: '' }))
      .catch(f => { if (f.name !== 'AbortError') setPreview({ next: [], error: failed(f) }) }), 300)
    return () => { clearTimeout(timer); abort.abort() }
  }, [schedule, zone, failed])

  return <FormDialog title={isNew ? 'New cron job' : `Edit ${job.id}`} failed={failed} onClose={onClose} onSubmit={async () => {
    const body = { schedule, chat: chat.trim(), timezone: zone || '', missed_run: missed, handler, callback_url: handler === 'http_callback' || handler === 'check' ? callback : '', ...(handler === 'check' ? check : { expect: '', max_seconds: 0 }), message: ['telegram', 'report', 'script'].includes(handler) ? message : '', ...(handler === 'script' ? script : { script: '', send_output: false }), period: handler === 'report' ? period : '' }
    await api(isNew ? base : `${base}/${job.id}`, { method: isNew ? 'POST' : 'PATCH', body: isNew ? { id, ...body } : body })
    await onSaved()
  }}>
    {isNew && <label>Name
      <input value={id} onChange={e => setId(e.target.value.toLowerCase().replace(/\s+/g, '-'))} pattern="[a-z][a-z0-9\-]{1,39}" maxLength={40} required autoFocus />
    </label>}
    <label>How often
      <select value={when_.kind} onChange={e => { if (e.target.value === 'custom') setCustom(schedule); change({ kind: e.target.value }) }}>
        <option value="minutes">Every few minutes</option><option value="daily">Daily</option><option value="weekly">Weekly</option>
        <option value="monthly">Monthly</option><option value="custom">Custom (cron)</option>
      </select>
    </label>
    {when_.kind === 'minutes' && <label>Every (minutes)
      <select value={when_.every} onChange={e => change({ every: Number(e.target.value) })}>{[1, 5, 10, 15, 20, 30].map(n => <option key={n}>{n}</option>)}</select>
    </label>}
    {when_.kind === 'weekly' && <label>On<select value={when_.weekday} onChange={e => change({ weekday: Number(e.target.value) })}>{days.map((d, i) => <option key={d} value={i}>{d}</option>)}</select></label>}
    {when_.kind === 'monthly' && <label>Day of the month
      <input type="number" min={1} max={31} value={when_.day} onChange={e => change({ day: e.target.value })} required />
      <small className="muted">A month without that day is skipped.</small>
    </label>}
    {['daily', 'weekly', 'monthly'].includes(when_.kind) && <label>At<input type="time" value={when_.time} onChange={e => change({ time: e.target.value })} required /></label>}
    {when_.kind === 'custom' && <>
      <label>Schedule
        <input value={custom} onChange={e => setCustom(e.target.value)} required />
        <small className="muted">minute (0–59) hour (0–23) day (1–31) month (1–12) weekday (0–7, 0 and 7 are Sunday). <code>*</code> every, <code>*/5</code> every fifth, <code>1-5</code> a range, <code>1,15</code> a list.</small>
      </label>
      <details>
        <summary>Examples</summary>
        <ul className="examples">
          {examples.map(([expression, meaning]) => <li key={expression}>
            <Button variant="text" onClick={() => setCustom(expression)}><code>{expression}</code></Button> <span className="muted">{meaning}</span>
          </li>)}
        </ul>
      </details>
    </>}
    {when_.kind !== 'minutes' && <label>Time zone
      <select value={zone || ''} onChange={e => setZone(e.target.value)}>{zones(zone).map(z => <option key={z} value={z}>{z || 'UTC'}</option>)}</select>
    </label>}
    <div role="status">
      {preview.error && <p className="warn">{preview.error}</p>}
      {!!preview.next.length && <p className="muted">Next runs, in your browser’s time: {preview.next.map(when).join(' · ')}</p>}
    </div>
    <label>If the server was off at that time
      <select value={missed} onChange={e => setMissed(e.target.value)}>
        <option value="skip">Skip it</option>
        <option value="catch_up">Run once when it is back</option>
      </select>
    </label>
    <HandlerFields handler={handler} setHandler={setHandler} callback={callback} setCallback={setCallback} message={message} setMessage={setMessage} period={period} setPeriod={setPeriod} context={{ path, name: id, failed }} check={check} setCheck={setCheck} script={script} setScript={setScript} chat={chat} setChat={setChat} />
  </FormDialog>
}
