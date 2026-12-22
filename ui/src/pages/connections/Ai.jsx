import { useState } from 'react'
import { api } from '../../api.js'
import Button from '../../components/Button.jsx'
import useSave from './useSave.js'

export default function Ai({ system, failed, reload }) {
  const [key, setKey] = useState('')
  const [model, setModel] = useState(system.settings.ai_model)
  const [perDay, setPerDay] = useState(system.settings.ai_per_day || '')
  const [note, setNote] = useState('')
  const [message, save] = useSave(failed, reload)
  const keySet = system.gemini_key_set

  async function ask() {
    setNote('Asking…')
    try {
      const { data } = await api('/ai', { method: 'POST', body: { prompt: 'Reply with the one word: ready' } })
      setNote(`${data.model} answered: ${data.text}`)
      await reload()
    } catch (failure) {
      setNote(failed(failure))
    }
  }

  return <form className="card" onSubmit={e => save(e, { ai_model: model.trim(), ai_per_day: Number(perDay), ...(key ? { gemini_key: key.trim() } : {}) }, () => setKey(''))}>
    <p className="muted">Sethu keeps the key. A project key with “Ask the AI model” can then ask questions. On Google’s free tier what you send may be used to improve their products, so send nothing private unless billing is on.</p>
    <label>Gemini API key {keySet && <small className="ok">one is saved</small>}
      <input type="password" autoComplete="off" value={key} onChange={e => setKey(e.target.value)} placeholder={keySet ? 'Leave empty to keep it' : 'From Google AI Studio'} />
    </label>
    <label>Model<input value={model} onChange={e => setModel(e.target.value)} placeholder="gemini-helium" /></label>
    <label>Calls a day, at most<input type="number" min={1} max={10000} value={perDay} onChange={e => setPerDay(e.target.value)} placeholder="50" />
      <small className="muted">{system.ai_calls_today} used today (the day changes at midnight UTC).</small>
    </label>
    <div className="actions">
      <Button type="submit" variant="primary">Save</Button>
      <Button onClick={ask}>Ask a test question</Button>
    </div>
    <p role="status">{message} {note}</p>
  </form>
}
