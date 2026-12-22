import { useState } from 'react'
import { api, setKey } from '../../api.js'
import Button from '../../components/Button.jsx'
import Confirm from '../../components/Confirm.jsx'

export default function SignInCode({ system, failed, reload }) {
  const [sent, setSent] = useState(false)
  const [code, setCode] = useState('')
  const [note, setNote] = useState('')
  const [asking, setAsking] = useState(false)

  async function act(work) {
    setNote('')
    try {
      await work()
    } catch (failure) {
      setNote(failed(failure))
    }
  }
  const submit = e => {
    e.preventDefault()
    act(async () => {
      const { data } = await api('/owner/2fa', { method: 'POST', body: sent ? { code: code.trim() } : {} })
      if (!data.key) return setSent(true)
      setKey(data.key)
      setSent(false)
      setCode('')
      await reload()
    })
  }

  if (system.two_factor) return <section className="card">
    <p><strong className="ok">On.</strong> Signing in needs your owner key and a code from your bot, and lasts 12 hours.</p>
    <p className="muted">The owner key alone no longer works for scripts. If Telegram cannot be reached, run <code>sethu owner reset</code> on the server.</p>
    <div className="actions"><Button onClick={() => setAsking(true)}>Turn off</Button></div>
    {asking && <Confirm title="Turn off the sign-in code?" label="Turn off" failed={failed} onCancel={() => setAsking(false)} onConfirm={async () => {
      await api('/owner/2fa', { method: 'DELETE' })
      setAsking(false)
      await reload()
    }}><p>Your owner key alone will open Sethu again.</p></Confirm>}
    <p role="status">{note}</p>
  </section>

  return <form className="card" onSubmit={submit}>
    <p className="muted">Your bot sends a 6-digit code to your own chat each time you sign in.</p>
    <ol className="steps">
      <li>Set up your bot and your chat number under <a href="#/connections/telegram">Connections, Telegram</a>, and check that a test message arrives.</li>
      <li>Press <b>Send me a code</b>, type the code here, and <b>Turn on</b>.</li>
    </ol>
    {sent && <label>Code from Telegram<input inputMode="numeric" autoComplete="one-time-code" value={code} onChange={e => setCode(e.target.value)} required autoFocus /></label>}
    <div className="actions"><Button type="submit" variant="primary">{sent ? 'Turn on' : 'Send me a code'}</Button></div>
    <p role="status">{note}</p>
  </form>
}
