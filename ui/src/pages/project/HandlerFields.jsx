export default function HandlerFields({ handler, setHandler, callback, setCallback, message, setMessage }) {
  return <>
    <label>What to do with it
      <select value={handler} onChange={e => setHandler(e.target.value)}>
        <option value="log">Just record it</option>
        <option value="http_callback">Send it on to an address</option>
        <option value="telegram">Tell me on Telegram</option>
      </select>
    </label>
    {handler === 'telegram' && <label>Message (optional)
      <textarea rows={3} maxLength={1000} value={message} onChange={e => setMessage(e.target.value)} />
      <small className="muted">A webhook’s content is added under it. Set up the bot in <a href="#/settings">Settings</a>.</small>
    </label>}
    {handler === 'http_callback' && <label>Address to send to
      <input type="url" value={callback} onChange={e => setCallback(e.target.value)} placeholder="https://example.com/hook" required />
      <small className="muted">Retried if it fails. It can arrive more than once; use the Idempotency-Key header.</small>
    </label>}
  </>
}
