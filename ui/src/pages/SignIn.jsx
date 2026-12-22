import { useState } from 'react'
import { api, setKey } from '../api.js'
import Button from '../components/Button.jsx'

export default function SignIn({ onSignedIn }) {
  const [value, setValue] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(event) {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      const key = value.trim()
      const { data } = await api('/me', { key })
      if (!data.scopes?.includes('owner')) throw new Error('That is a project key. Sign in with your owner key.')
      setKey(key)
      // A server with no projects yet starts at the setup list.
      const projects = await api('/projects')
      if (!projects.data.length && !window.location.hash.replace(/^#\/?/, '')) window.location.hash = '#/setup'
      onSignedIn()
    } catch (failure) {
      setError(failure.message)
      setBusy(false)
    }
  }

  return <main className="signin">
    <form className="card" onSubmit={submit}>
      <img src="https://projects.eknath.dev/img/sethu/logo.svg" alt="" width="56" height="56" />
      <h1>Sethu</h1>
      <label>Owner key
        <input type="password" autoComplete="current-password" value={value} onChange={e => setValue(e.target.value)} required autoFocus />
      </label>
      {error && <p className="alert" role="alert">{error}</p>}
      <Button type="submit" variant="primary" disabled={busy}>{busy ? 'Checking…' : 'Sign in'}</Button>
      <p className="muted">The first key is in <code>owner.key</code>, beside the database. Lost it? Run <code>sethu owner reset</code> on the server.</p>
    </form>
  </main>
}
