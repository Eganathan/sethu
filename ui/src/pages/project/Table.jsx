import { useState } from 'react'
import { api } from '../../api.js'
import Button from '../../components/Button.jsx'
import IconButton from '../../components/IconButton.jsx'
import Confirm from '../../components/Confirm.jsx'
import useLoad from '../../components/useLoad.js'
import Designer from './Designer.jsx'
import Records from './Records.jsx'
import ApiHelp from './ApiHelp.jsx'

export default function Table({ path, project, name, view, failed }) {
  const address = `${path}/tables/${encodeURIComponent(name)}`
  const { data, error, reload } = useLoad(address, failed)
  const [deleting, setDeleting] = useState(false)
  const [typed, setTyped] = useState('')

  if (error) return <p className="alert" role="alert">{error}</p>
  if (!data) return <p className="muted" role="status">Loading…</p>
  const { table, records, review } = data
  const latest = [...table.versions].reverse().find(v => !v.retired)
  const shared = { address, project, table, latest, records, review, failed, reload }

  return <>
    <div className="head">
      <div>
        <h2><a href={`#/projects/${project}/tables`}>Tables</a> / {table.name}</h2>
        <p className="muted">{latest ? `Version ${latest.version} is published · ${records} ${records === 1 ? 'row' : 'rows'}` : 'Not published yet'}</p>
      </div>
      <IconButton icon="trash" danger label="Delete table" onClick={() => { setTyped(''); setDeleting(true) }} />
    </div>
    <ul className="chips">
      {[['fields', 'Fields and access'], ['data', 'Data'], ['api', 'REST API']].map(([id, label]) => <li key={id}>
        <a href={`#/projects/${project}/tables/${name}/${id}`} aria-current={view === id ? 'page' : undefined}>{label}</a>
      </li>)}
    </ul>
    {view === 'fields' && <Designer {...shared} />}
    {view === 'data' && (latest ? <Records {...shared} /> : <p className="card muted">Publish the table first.</p>)}
    {view === 'api' && (latest ? <ApiHelp {...shared} path={path} /> : <p className="card muted">Publish the table first.</p>)}
    {deleting && <Confirm title={`Delete ${name}?`} failed={failed} disabled={typed !== name} onCancel={() => setDeleting(false)} onConfirm={async () => {
      await api(`${address}?confirm=${encodeURIComponent(name)}`, { method: 'DELETE' })
      window.location.hash = `#/projects/${project}/tables`
    }}>
      <p>The table, every version and all its rows are deleted. This cannot be undone.</p>
      <label>Type <code>{name}</code> to confirm<input value={typed} onChange={e => setTyped(e.target.value)} /></label>
    </Confirm>}
  </>
}
