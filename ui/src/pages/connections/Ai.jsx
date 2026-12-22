import { useState } from 'react'
import { api } from '../../api.js'
import Button from '../../components/Button.jsx'
import Saved from '../../components/Saved.jsx'
import useSave from './useSave.js'

export default function Ai({ system, failed, reload }) {
  const { ai_model: model, ai_per_day: perDay } = system.settings
  const [note, setNote] = useState('')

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

  return <Saved title="Gemini" ready={system.gemini_key_set} status={note}
    about="Sethu keeps the key. A project key with “Ask the AI model” can then ask questions. On Google’s free tier what you send may be used to improve their products, so send nothing private unless billing is on."
    rows={[['API key', system.gemini_key_set && 'Saved, hidden'], ['Model', model || 'gemini-helium (the default)'], ['Calls a day', `${system.ai_calls_today} used today of ${perDay || 50}`]]}
    actions={<Button onClick={ask}>Ask a test question</Button>}>
    {done => <Model system={system} failed={failed} reload={reload} done={done} />}
  </Saved>
}

function Model({ system, failed, reload, done }) {
  const [key, setKey] = useState('')
  const [model, setModel] = useState(system.settings.ai_model)
  const [perDay, setPerDay] = useState(system.settings.ai_per_day || '')
  const [error, save] = useSave(failed, reload)

  return <form onSubmit={e => { e.preventDefault(); save({ ai_model: model.trim(), ai_per_day: Number(perDay), ...(key ? { gemini_key: key.trim() } : {}) }, done) }}>
    <label>Gemini API key
      <input type="password" autoComplete="off" value={key} onChange={e => setKey(e.target.value)} placeholder={system.gemini_key_set ? 'Leave empty to keep the saved one' : 'From Google AI Studio'} />
    </label>
    <label>Model<input value={model} onChange={e => setModel(e.target.value)} placeholder="gemini-helium" /></label>
    <label>Calls a day, at most<input type="number" min={1} max={10000} value={perDay} onChange={e => setPerDay(e.target.value)} placeholder="50" />
      <small className="muted">The day changes at midnight UTC.</small>
    </label>
    <div className="actions"><Button type="submit" variant="primary">Save</Button></div>
    <p role="status">{error}</p>
  </form>
}
