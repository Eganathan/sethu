import { useState } from 'react'
import { api, download } from '../../api.js'
import Button from '../../components/Button.jsx'
import Confirm from '../../components/Confirm.jsx'
import IconButton from '../../components/IconButton.jsx'
import Saved from '../../components/Saved.jsx'
import useLoad from '../../components/useLoad.js'

const kinds = [['preference', 'Preferences'], ['goal', 'Goals'], ['todo', 'To-dos'], ['feedback', 'Feedback'], ['note', 'Notes']]
const days = 14

export default function Smriti({ system, failed, reload }) {
  const repo = system.settings.smriti_repo
  const [removing, setRemoving] = useState(false)

  return <>
    <Saved title="Repository" ready={repo !== ''} rows={[['Memory is kept in', repo]]}
      actions={<IconButton icon="trash" danger label="Remove" of="Smriti" onClick={() => setRemoving(true)} />}>
      {done => <Connect repo={repo} failed={failed} reload={reload} done={done} />}
    </Saved>
    {repo && <Memory key={repo} repo={repo} failed={failed} />}
    {removing && <Confirm title="Remove Smriti?" label="Remove" failed={failed} onCancel={() => setRemoving(false)} onConfirm={async () => {
      await api('/smriti', { method: 'DELETE' })
      setRemoving(false)
      await reload()
    }}><p>The server forgets the repository and its token. The files stay on GitHub.</p></Confirm>}
  </>
}

function Connect({ repo, failed, reload, done }) {
  const [name, setName] = useState(repo)
  const [token, setToken] = useState('')
  const [status, setStatus] = useState('')

  async function connect(e) {
    e.preventDefault()
    setStatus('Checking…')
    try {
      await api('/smriti', { method: 'PUT', body: { repo: name.trim(), token: token.trim() } })
      await reload()
      done('Saved.')
    } catch (failure) {
      setStatus(failed(failure))
    }
  }

  return <form onSubmit={connect}>
    <ol className="steps">
      <li>On GitHub, make a <b>private</b> repository with a README.</li>
      <li>Under Settings, Developer settings, make a fine-grained token for <b>that repository only</b>, with <b>Contents</b> and <b>Issues</b> set to <b>Read and write</b>.</li>
      <li>Enter both here and press <b>Save</b>.</li>
    </ol>
    <label>Repository<input value={name} onChange={e => setName(e.target.value)} placeholder="owner/name" required /></label>
    <label>Token<input type="password" autoComplete="off" value={token} onChange={e => setToken(e.target.value)} required /></label>
    <div className="actions"><Button type="submit" variant="primary">Save</Button></div>
    <p role="status">{status}</p>
  </form>
}

function Memory({ repo, failed }) {
  const { data: entries, error, reload } = useLoad('/smriti/entries', failed)
  const [kind, setKind] = useState('preference')
  const [text, setText] = useState('')
  const [search, setSearch] = useState('')
  const [deleting, setDeleting] = useState(null)
  const [status, setStatus] = useState('')

  async function act(work) {
    setStatus('')
    try {
      await work()
      await reload()
      return true
    } catch (failure) {
      setStatus(failed(failure))
      return false
    }
  }
  async function add(e) {
    e.preventDefault()
    if (await act(() => api('/smriti/entries', { method: 'POST', body: { kind, text } }))) setText('')
  }
  const change = (entry, body) => act(() => api(`/smriti/entries/${entry.id}`, { method: 'PATCH', body }))

  if (error) return <p className="alert" role="alert">{error}</p>
  if (!entries) return <p className="muted" role="status">Loading…</p>

  const q = search.toLowerCase()
  const found = entries.filter(e => `${e.text} ${e.project || ''}`.toLowerCase().includes(q))
  const waiting = found.filter(e => e.state === 'proposed')
  const row = entry => <li key={entry.id}>
    <div className="card">
      <span className="post">{entry.text}</span>
      {entry.replies?.map(reply => <span className="post muted" key={reply.at + reply.text}>You: {reply.text}</span>)}
      <small className="muted">{[entry.by, entry.project, entry.state !== 'active' && entry.state, new Date(entry.created_at).toLocaleDateString()].filter(Boolean).join(' · ')}</small>
      <div className="actions">
        {entry.issue > 0 && <IconButton icon="link" label="Open on GitHub" of={entry.text} href={`https://github.com/${repo}/issues/${entry.issue}`} />}
        {entry.state === 'proposed' && <IconButton icon="check" label="Approve" of={entry.text} onClick={() => change(entry, { state: 'active' })} />}
        {entry.state === 'active' && ['goal', 'todo', 'feedback'].includes(entry.kind) && <IconButton icon="check" label="Done" of={entry.text} onClick={() => change(entry, { state: 'done' })} />}
        {entry.kind === 'note' && entry.state === 'active' && !entry.keep && <Button variant="text" onClick={() => change(entry, { keep: true })}>Keep</Button>}
        <IconButton icon="trash" danger label="Delete" of={entry.text} onClick={() => setDeleting(entry)} />
      </div>
    </div>
  </li>

  return <>
    <form className="card" aria-label="New entry" onSubmit={add}>
      <h2>Remember something</h2>
      <label>Kind<select value={kind} onChange={e => setKind(e.target.value)}>
        {kinds.map(([id]) => <option key={id} value={id}>{id === 'todo' ? 'to-do' : id}</option>)}
      </select></label>
      <label>What<textarea rows={3} maxLength={2000} required value={text} onChange={e => setText(e.target.value)} /></label>
      <div className="actions"><Button type="submit" variant="primary">Add</Button></div>
      <p role="status">{status}</p>
    </form>
    <label>Search<input type="search" value={search} onChange={e => setSearch(e.target.value)} /></label>
    {waiting.length > 0 && <section aria-label="Waiting for you"><h2>Waiting for you</h2><ul className="list">{waiting.map(row)}</ul></section>}
    {kinds.map(([id, title]) => {
      const list = found.filter(e => e.kind === id && e.state !== 'proposed' && e.state !== 'replaced')
      return list.length > 0 && <section key={id} aria-label={title}><h2>{title}</h2><ul className="list">{list.map(row)}</ul></section>
    })}
    {entries.length === 0 && <p className="muted">Nothing remembered yet.</p>}
    <p className="muted">Notes and finished items leave what agents read after {days} days, and are deleted after 90. Agents use a key from <a href="#/settings">Settings, Sethu keys</a> and start at <code>/api/v1/smriti/brief</code>.</p>
    <div className="actions"><Button onClick={() => act(() => download('/smriti/export', 'smriti.json'))}>Download everything</Button></div>
    {deleting && <Confirm title="Delete this entry?" failed={failed} onCancel={() => setDeleting(null)} onConfirm={async () => {
      await api(`/smriti/entries/${deleting.id}`, { method: 'DELETE' })
      setDeleting(null)
      await reload()
    }}><p>{deleting.text}</p><p className="muted">It stays in the repository’s history.</p></Confirm>}
  </>
}
