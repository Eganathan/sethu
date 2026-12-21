import { useCallback, useEffect, useState } from 'react'
import { api } from '../../api.js'
import Button from '../../components/Button.jsx'
import { when } from '../../util.js'

export default function Activity({ project, counts, failed, reload }) {
  const [events, setEvents] = useState(null)
  const [status, setStatus] = useState('')
  const [cursor, setCursor] = useState('')
  const [error, setError] = useState('')

  const load = useCallback(async after => {
    try {
      const query = new URLSearchParams({ 'filter.project': project, ...(status ? { 'filter.status': status } : {}), ...(after ? { cursor: after } : {}) })
      const answer = await api(`/events?${query}`)
      setEvents(current => after ? [...current, ...answer.data] : answer.data)
      setCursor(answer.page.next_cursor || '')
      setError('')
    } catch (failure) {
      setError(failed(failure))
    }
  }, [project, status, failed])
  useEffect(() => { load() }, [load])

  async function act(path, method) {
    try {
      await api(path, { method })
      await load()
      reload()
    } catch (failure) {
      setError(failed(failure))
    }
  }

  return <>
    <div className="head">
      <p className="muted">{counts.done} done · {counts.pending + counts.running} waiting · {counts.dead} failed</p>
      <div className="actions">
        <select aria-label="Filter by status" value={status} onChange={e => setStatus(e.target.value)}>
          <option value="">All</option>
          <option value="done">Done</option>
          <option value="pending">Waiting</option>
          <option value="dead">Failed</option>
        </select>
        <Button onClick={() => { load(); reload() }}>Refresh</Button>
      </div>
    </div>
    {error && <p className="alert" role="alert">{error}</p>}
    {events?.length === 0 && <p className="card muted">Nothing here.</p>}
    <ul className="list">
      {events?.map(e => <li className="card" key={e.id}>
        <strong>{e.source}</strong>
        <span className="muted">{e.type} · {when(e.created_at)}</span>
        <span className={e.status === 'dead' ? 'warn' : e.status === 'done' ? 'ok' : 'muted'}>{e.status === 'dead' ? 'failed' : e.status}</span>
        {e.last_error && <span className="warn">{e.last_error}</span>}
        {(e.status === 'done' || e.status === 'dead') && <span className="actions end">
          <Button onClick={() => act(`/events/${e.id}/replay`, 'POST')}>Replay</Button>
          <Button variant="text" onClick={() => act(`/events/${e.id}`, 'DELETE')}>Delete</Button>
        </span>}
        {e.payload && <details><summary>Payload</summary><pre>{e.payload}</pre></details>}
        {e.output && <details><summary>Result</summary><pre>{e.output}</pre></details>}
      </li>)}
    </ul>
    {cursor && <Button onClick={() => load(cursor)}>Load more</Button>}
  </>
}
