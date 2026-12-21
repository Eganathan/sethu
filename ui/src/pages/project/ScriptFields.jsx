import useLoad from '../../components/useLoad.js'

export default function ScriptFields({ script, setScript, message, setMessage, failed }) {
  const { data, error } = useLoad('/scripts', failed)
  return <>
    <label>Script
      <select value={script.script} onChange={e => setScript({ ...script, script: e.target.value })} required>
        <option value="">Choose…</option>
        {data?.scripts.map(s => <option key={s.name}>{s.name}</option>)}
      </select>
      <small className="muted">{error || (data && !data.scripts.length ? `No scripts yet. Add an executable file to ${data.folder}.` : 'Test it on the Scripts page.')}</small>
    </label>
    <label className="check"><input type="checkbox" checked={script.send_output} onChange={e => setScript({ ...script, send_output: e.target.checked })} /> Send what it prints to Telegram</label>
    {script.send_output && <label>Heading (optional)<input value={message} onChange={e => setMessage(e.target.value)} maxLength={200} /></label>}
    <p className="muted">Stopped after a minute. A failure is not retried; you can replay it.</p>
  </>
}
