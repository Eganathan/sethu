import { useState } from 'react'
import { api } from '../../api.js'
import Button from '../../components/Button.jsx'
import Confirm from '../../components/Confirm.jsx'
import useLoad from '../../components/useLoad.js'
import useSave from '../connections/useSave.js'

export default function Announcements({ system, failed, reload }) {
  const on = system.settings.announce_channel
  const [channel, setChannel] = useState(on)
  const [text, setText] = useState('')
  const [asking, setAsking] = useState(false)
  const [note, setNote] = useState('')
  const [message, save] = useSave(failed, reload)
  const posts = useLoad('/announce', failed)

  return <>
    <form className="card" onSubmit={e => save(e, { announce_channel: channel.trim() })}>
      {!system.telegram_token_set && <p className="alert">First set up your bot under <a href="#/connections/telegram">Connections, Telegram</a>.</p>}
      <ol className="steps">
        <li>In Telegram, make a channel (New Channel). Choose <b>Public</b> and give it a link, such as <code>t.me/yourchannel</code>.</li>
        <li>Open the channel’s <b>Administrators</b>, add your bot, and let it post messages.</li>
        <li>Below, write <code>@yourchannel</code>: the link’s last part with @ in front. Then <b>Add</b>.</li>
      </ol>
      <label>Channel<input value={channel} onChange={e => setChannel(e.target.value)} placeholder="@yourchannel or -100…" /></label>
      <div className="actions">
        <Button type="submit" variant="primary">{on ? 'Save' : 'Add'}</Button>
        {on && <Button onClick={async e => { await save(e, { announce_channel: '' }); setChannel('') }}>Remove</Button>}
      </div>
      <p role="status">{message}</p>
    </form>
    {on && <form className="card" onSubmit={e => { e.preventDefault(); setNote(''); setAsking(true) }}>
      <label>New post<textarea rows={5} maxLength={3500} required value={text} onChange={e => setText(e.target.value)} /></label>
      <div className="actions"><Button type="submit" variant="primary">Post</Button></div>
      <p role="status">{note}</p>
      <p className="muted">Agents post with a project key that may “Post announcements”: send {'{"text": "…"}'} to <code>/api/v1/announce</code>. At most 20 a day.</p>
    </form>}
    {posts.data?.length > 0 && <ul className="list">
      {posts.data.map(post => <li className="card" key={post.at + post.text}>
        <div><p>{post.text}</p><small className="muted">{new Date(post.at).toLocaleString()} · {post.by}</small></div>
      </li>)}
    </ul>}
    {asking && <Confirm title={`Post to ${on}?`} label="Post" variant="primary" failed={failed} onCancel={() => setAsking(false)} onConfirm={async () => {
      await api('/announce', { method: 'POST', body: { text } })
      setAsking(false)
      setText('')
      setNote('Posted.')
      posts.reload()
    }}><p>Everyone in the channel will see it.</p></Confirm>}
  </>
}
