import { download } from '../../api.js'
import Button from '../../components/Button.jsx'
import { CopyButton } from '../../components/Secret.jsx'
import useLoad from '../../components/useLoad.js'

const anchor = title => 'doc-' + title.replace(/[^a-z0-9]+/gi, '-').toLowerCase()

function save(name, text) {
  const link = document.createElement('a')
  link.href = URL.createObjectURL(new Blob([text], { type: 'text/markdown' }))
  link.download = name
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 1000)
}

// The project's API, written by the server from what the project has.
export default function ApiDocs({ path, project, failed }) {
  const { data, error } = useLoad(`${path}/docs?base=${encodeURIComponent(window.location.origin)}`, failed)
  if (error) return <p className="alert" role="alert">{error}</p>
  if (!data) return <p className="muted" role="status">Loading…</p>

  return <div className="docs">
    <div className="head">
      <p className="muted">Everything an app can call in this project.</p>
      <div className="actions">
        <CopyButton text={data.markdown} label="Copy all as Markdown" />
        <Button onClick={() => save(`${project}-api.md`, data.markdown)}>Download Markdown</Button>
        <Button onClick={() => download(`${path}/openapi.json`, `${project}-openapi.json`).catch(failed)}>OpenAPI (tables)</Button>
      </div>
    </div>
    <ul className="chips">{data.sections.map(s => <li key={s.title}>
      <Button variant="text" onClick={() => document.getElementById(anchor(s.title)).scrollIntoView({ behavior: 'smooth' })}>{s.title}</Button>
    </li>)}</ul>
    {data.sections.map(s => <section className="card" key={s.title} id={anchor(s.title)}>
      <h2>{s.title}</h2>
      {s.blocks.map((b, i) => b.code ? <div key={i}><pre>{b.code}</pre><CopyButton text={b.code} /></div>
        : b.table ? <div className="scroll" key={i}><table>
          <thead><tr>{b.table[0].map(h => <th key={h}>{h}</th>)}</tr></thead>
          <tbody>{b.table.slice(1).map((row, r) => <tr key={r}>{row.map((c, n) => <td key={n}>{c}</td>)}</tr>)}</tbody>
        </table></div>
          : <p key={i}>{b.text}</p>)}
    </section>)}
  </div>
}
