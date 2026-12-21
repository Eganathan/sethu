import { useState } from 'react'
import { api } from '../../api.js'
import Button from '../../components/Button.jsx'

const common = ['date', 'time', 'weekday', 'project', 'name']
const server = ['disk_free', 'disk_used', 'disk_percent', 'memory_used', 'memory_free', 'uptime', 'events_done', 'events_failed']

// A message with {placeholders}, and what it would look like if sent now.
export default function MessageField({ message, setMessage, context, webhook }) {
  const [preview, setPreview] = useState(null)
  const add = name => setMessage(message + `{${name}}`)

  async function show() {
    try {
      const { data } = await api(`${context.path}/preview`, { method: 'POST', body: { name: context.name, message } })
      setPreview(data)
    } catch (failure) {
      setPreview({ text: context.failed(failure), unknown: [] })
    }
  }

  return <>
    <label>Message (optional)
      <textarea rows={3} maxLength={1000} value={message} onChange={e => setMessage(e.target.value)} />
      <small className="muted">{webhook ? 'Empty sends what arrived. Pick fields with {payload.repository.name}, or all of it with {payload}.' : 'Empty sends the job’s name.'} Set up the bot in <a href="#/settings">Settings</a>.</small>
    </label>
    <div className="chips" aria-label="Insert a placeholder">
      {[...common, ...(webhook ? ['payload'] : []), ...server].map(name => <Button key={name} variant="text" onClick={() => add(name)}><code>{`{${name}}`}</code></Button>)}
    </div>
    <Button onClick={show}>Preview</Button>
    {preview && <div role="status">
      <pre>{preview.text}</pre>
      {!!preview.unknown.length && <p className="warn">Not filled: {preview.unknown.map(n => `{${n}}`).join(', ')}</p>}
    </div>}
  </>
}
