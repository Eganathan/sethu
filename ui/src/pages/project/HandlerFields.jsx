import MessageField from './MessageField.jsx'
import ScriptFields from './ScriptFields.jsx'

export default function HandlerFields({ handler, setHandler, callback, setCallback, message, setMessage, period, setPeriod, context, check, setCheck, script, setScript, chat, setChat }) {
  return <>
    <label>What to do with it
      <select value={handler} onChange={e => setHandler(e.target.value)}>
        <option value="log">Just record it</option>
        <option value="http_callback">Send it on to an address</option>
        <option value="telegram">Tell me on Telegram</option>
        {setPeriod && <option value="report">Send a server status report</option>}
        {setCheck && <option value="check">Check a page is up</option>}
        <option value="script">Run a script on the server</option>
      </select>
    </label>
    {handler === 'script' && <ScriptFields script={script} setScript={setScript} message={message} setMessage={setMessage} failed={context.failed} />}
    {handler === 'check' && <>
      <label>Page to open<input type="url" value={callback} onChange={e => setCallback(e.target.value)} placeholder="https://example.com" required /></label>
      <label>It must contain (optional)<input value={check.expect} onChange={e => setCheck({ ...check, expect: e.target.value })} maxLength={200} /></label>
      <label>Too slow after (seconds, optional)<input type="number" min={0} max={60} value={check.max_seconds || ''} onChange={e => setCheck({ ...check, max_seconds: Number(e.target.value) })} /></label>
      <p className="muted">You are told on Telegram when it fails, after a few tries, and again when it works.</p>
    </>}
    {handler === 'report' && <>
      <label>It covers
        <select value={period} onChange={e => setPeriod(e.target.value)}>
          <option value="day">The last day</option><option value="week">The last week</option><option value="month">The last month</option>
        </select>
        <small className="muted">Disk, memory, events run and failed, traffic and backups. Sent to Telegram.</small>
      </label>
      <label>Heading (optional)<input value={message} onChange={e => setMessage(e.target.value)} maxLength={200} /></label>
    </>}
    {handler === 'telegram' && <MessageField message={message} setMessage={setMessage} context={context} webhook={!setPeriod} />}
    <label>Telegram chat for this one (optional)
      <input value={chat} onChange={e => setChat(e.target.value)} placeholder="-1001234567890:45" />
      <small className="muted">Its messages and failures go there instead of the project’s chat.</small>
    </label>
    {handler === 'http_callback' && <label>Address to send to
      <input type="url" value={callback} onChange={e => setCallback(e.target.value)} placeholder="https://example.com/hook" required />
      <small className="muted">Retried if it fails. It can arrive more than once; use the Idempotency-Key header.</small>
    </label>}
  </>
}
