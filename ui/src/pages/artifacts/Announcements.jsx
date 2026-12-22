import { useState } from 'react'
import { api } from '../../api.js'
import Button from '../../components/Button.jsx'
import Confirm from '../../components/Confirm.jsx'
import useLoad from '../../components/useLoad.js'
import useSave from '../connections/useSave.js'

export default function Announcements({ system, failed, reload }) {
  const on = system.settings.announce_channel
  const [channel, setChannel] = useState(on)
  const [kind, setKind] = useState(on.startsWith('-') ? 'private' : 'public')
  const [text, setText] = useState('')
  const [asking, setAsking] = useState(false)
  const [note, setNote] = useState('')
  const [message, save] = useSave(failed, reload)
  const posts = useLoad('/announce', failed)
  const templates = useLoad('/announce/templates', failed)
  const [name, setName] = useState('')

  async function template(method, path, body, done) {
    try {
      await api(path, { method, body })
      await templates.reload()
      setNote(done)
    } catch (failure) {
      setNote(failed(failure))
    }
  }
  const [found, setFound] = useState([])
  const [looking, setLooking] = useState('')

  async function find() {
    setLooking('Looking…')
    try {
      const { data } = await api('/telegram/channels', { method: 'POST' })
      setFound(data)
      setLooking(data.length ? 'Choose your channel.' : 'Nothing yet. Post any message in the channel, then try again.')
    } catch (failure) {
      setLooking(failed(failure))
    }
  }

  return <>
    <form className="card" onSubmit={e => save(e, { announce_channel: channel.trim() })}>
      {!system.telegram_token_set && <p className="alert">First set up your bot under <a href="#/connections/telegram">Connections, Telegram</a>.</p>}
      <fieldset className="choice">
        <legend>The channel is</legend>
        {['public', 'private'].map(k => <label className="check" key={k}>
          <input type="radio" name="kind" checked={kind === k} onChange={() => { setKind(k); setChannel(''); setFound([]); setLooking('') }} /> {k === 'public' ? 'Public' : 'Private'}
        </label>)}
      </fieldset>
      <ol className="steps">
        <li>In Telegram, make a {kind} channel (New Channel).</li>
        <li>Open the channel’s <b>Administrators</b>, add your bot, and let it post messages.</li>
        <li>{kind === 'public' ? <>Below, write <code>@yourchannel</code>: the last part of its link with @ in front.</> : <>Post any message in the channel, then press <b>Find my channel</b> and choose it. An invite link will not do.</>}</li>
        <li>Press <b>{on ? 'Save' : 'Add'}</b>.</li>
      </ol>
      {kind === 'public'
        ? <label>Channel<input value={channel} onChange={e => setChannel(e.target.value)} placeholder="@yourchannel" required /></label>
        : <>
          <div className="actions"><Button onClick={find} disabled={!system.telegram_token_set}>Find my channel</Button></div>
          {found.length > 0 && <div className="actions">{found.map(c => <Button key={c.id} onClick={() => { setChannel(c.id); setFound([]); setLooking('') }}>{c.name}</Button>)}</div>}
          {looking && <p role="status">{looking}</p>}
          {channel && <p className="muted">Chosen: <code>{channel}</code></p>}
        </>}
      <div className="actions">
        <Button type="submit" variant="primary" disabled={!channel}>{on ? 'Save' : 'Add'}</Button>
        {on && <Button onClick={async e => { await save(e, { announce_channel: '' }); setChannel('') }}>Remove</Button>}
      </div>
      <p role="status">{message}</p>
    </form>
    {on && <form className="card" onSubmit={e => { e.preventDefault(); setNote(''); setAsking(true) }}>
      {templates.data?.length > 0 && <div className="actions">
        {templates.data.map(t => <Button key={t.name} onClick={() => { setText(t.text); setName(t.name); setNote('') }}>{t.name}</Button>)}
      </div>}
      <label>New post<textarea rows={5} maxLength={3500} required value={text} onChange={e => setText(e.target.value)} /></label>
      <div className="actions"><Button type="submit" variant="primary">Post</Button></div>
      <label>Template name<input value={name} maxLength={40} onChange={e => setName(e.target.value)} placeholder="To reuse this wording" /></label>
      <div className="actions">
        <Button disabled={!name.trim() || !text.trim()} onClick={() => template('POST', '/announce/templates', { name, text }, 'Template saved.')}>Save as template</Button>
        {templates.data?.some(t => t.name === name) && <Button onClick={() => template('DELETE', `/announce/templates?name=${encodeURIComponent(name)}`, undefined, 'Template deleted.')}>Delete template</Button>}
      </div>
      <p role="status">{note}</p>
      <p className="muted">Agents post with a project key that may “Post announcements”: send {'{"text": "…"}'} to <code>/api/v1/announce</code>. At most 20 a day.</p>
    </form>}
    {posts.data?.length > 0 && <h2>Last post</h2>}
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
