import { useState } from 'react'
import { api } from '../../api.js'
import Button from '../../components/Button.jsx'
import FormDialog from '../../components/FormDialog.jsx'
import useLoad from '../../components/useLoad.js'
import { access } from './access.js'
import Table from './Table.jsx'

export default function Tables({ path, project, table, view, failed }) {
  if (table) return <Table key={table} path={path} project={project} name={table} view={view || 'fields'} failed={failed} />
  return <List path={path} project={project} failed={failed} />
}

function List({ path, project, failed }) {
  const { data: tables, error } = useLoad(`${path}/tables`, failed)
  const [adding, setAdding] = useState(false)
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')

  return <>
    <div className="head">
      <p className="muted">Declare the fields, publish, and the table has a REST API.</p>
      <Button variant="primary" onClick={() => setAdding(true)}>New table</Button>
    </div>
    {error && <p className="alert" role="alert">{error}</p>}
    {tables?.length === 0 && <p className="card muted">No tables yet.</p>}
    <ul className="grid">
      {tables?.map(t => <li key={t.name}>
        <a className="card link" href={`#/projects/${project}/tables/${t.name}`}>
          <strong>{t.name}</strong>
          <span className="muted">{t.latest ? `version ${t.latest} · ${t.records} ${t.records === 1 ? 'row' : 'rows'}` : 'not published yet'}</span>
          <span className={t.access === 'public' ? 'warn' : 'muted'}>{access[t.access].label}</span>
        </a>
      </li>)}
    </ul>
    {adding && <FormDialog title="New table" submitLabel="Create" failed={failed} onClose={() => setAdding(false)} onSubmit={async () => {
      await api(`${path}/tables`, { method: 'POST', body: { name, description } })
      window.location.hash = `#/projects/${project}/tables/${name}`
    }}>
      <label>Name
        <input value={name} onChange={e => setName(e.target.value.toLowerCase().replace(/\s+/g, '_'))} pattern="[a-z][a-z0-9_\-]{0,39}" maxLength={40} required autoFocus />
        <small className="muted">It becomes part of the address: /api/v1/{project}/{name || 'name'}</small>
      </label>
      <label>Description (optional)<input value={description} onChange={e => setDescription(e.target.value)} maxLength={240} /></label>
    </FormDialog>}
  </>
}
