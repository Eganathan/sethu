import Button from '../components/Button.jsx'
import useLoad from '../components/useLoad.js'
import { bytes, duration, when } from '../util.js'

export default function Health({ failed }) {
  const { data: s, error, reload } = useLoad('/system', failed)
  if (error) return <p className="alert" role="alert">{error}</p>
  if (!s) return <p className="muted" role="status">Loading…</p>

  const backup = s.last_backup
  const problems = [
    ...(backup?.failed ? [`The last backup failed: ${backup.result}`] : []),
    ...s.webhooks_not_ready.map(n => `Webhook ${n} has no secret, so it refuses everything.`),
    ...(s.events.dead ? [`${s.events.dead} events failed. See each project's Activity.`] : []),
    ...(s.disk.total_bytes && s.disk.free_bytes / s.disk.total_bytes < 0.1 ? ['Less than 10% of the disk is free.'] : []),
  ]
  const tiles = [
    ['Memory in use', bytes(s.memory.in_use_bytes), s.memory.peak_bytes ? `peak ${bytes(s.memory.peak_bytes)}` : ''],
    ...(s.memory.server_total_bytes ? [['Server memory free', bytes(s.memory.server_available_bytes), `of ${bytes(s.memory.server_total_bytes)}`]] : []),
    ['CPU used', `${s.cpu_seconds.toFixed(1)} s`, `in ${duration(s.uptime_seconds)} up`],
    ['Disk free', bytes(s.disk.free_bytes), `of ${bytes(s.disk.total_bytes)}`],
    ['Database', bytes(s.database.database_bytes), [[s.database.records, 'row'], [s.database.items, 'item'], [s.database.live_keys, 'key']].map(([n, word]) => `${n} ${word}${n === 1 ? '' : 's'}`).join(', ')],
    ['Events', s.events.done + s.events.pending + s.events.running + s.events.dead, `${s.events.pending + s.events.running} waiting, ${s.events.dead} failed`],
    ['Set up', s.projects, `projects, ${s.webhooks} webhooks, ${s.jobs} jobs`],
  ]

  return <>
    <div className="head">
      <h1>Health</h1>
      <Button onClick={reload}>Refresh</Button>
    </div>
    <section className="card">
      {problems.length ? <ul>{problems.map(p => <li className="warn" key={p}>{p}</li>)}</ul> : <p className="ok">All is well.</p>}
      <p className="muted">Version {s.version} · started {when(s.started_at)}{s.database.oldest_waiting ? ` · oldest waiting event ${when(s.database.oldest_waiting)}` : ''}</p>
    </section>
    <ul className="grid">
      {tiles.map(([label, value, note]) => <li key={label}><div className="card stat">
        <span className="muted">{label}</span>
        <strong>{value}</strong>
        <span className="muted">{note}</span>
      </div></li>)}
    </ul>
    <section className="card">
      <h2>Traffic</h2>
      <p className="muted">What Sethu sent and received, without headers or encryption. Your provider’s figure is the one that counts.</p>
      <table>
        <thead><tr><th>Month</th><th>Requests</th><th>Received</th><th>Sent</th></tr></thead>
        <tbody>{s.usage.map(u => <tr key={u.month}><td>{u.month}</td><td>{u.requests}</td><td>{bytes(u.bytes_in)}</td><td>{bytes(u.bytes_out)}</td></tr>)}</tbody>
      </table>
    </section>
  </>
}
