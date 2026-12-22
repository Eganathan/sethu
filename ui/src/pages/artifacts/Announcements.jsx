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
      <p className="muted">Make a Telegram channel and add your bot as an admin that may post. {!system.telegram_token_set && <>First save the bot token under <a href="#/connections/telegram">Connections</a>.</>}</p>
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
