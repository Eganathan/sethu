import MessageField from './MessageField.jsx'

export default function HandlerFields({ handler, setHandler, callback, setCallback, message, setMessage, period, setPeriod, context }) {
  return <>
    <label>What to do with it
      <select value={handler} onChange={e => setHandler(e.target.value)}>
        <option value="log">Just record it</option>
        <option value="http_callback">Send it on to an address</option>
        <option value="telegram">Tell me on Telegram</option>
        {setPeriod && <option value="report">Send a server status report</option>}
      </select>
    </label>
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
    {handler === 'http_callback' && <label>Address to send to
      <input type="url" value={callback} onChange={e => setCallback(e.target.value)} placeholder="https://example.com/hook" required />
      <small className="muted">Retried if it fails. It can arrive more than once; use the Idempotency-Key header.</small>
    </label>}
  </>
}
