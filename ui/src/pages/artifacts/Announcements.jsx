import { useState } from 'react'
import { api } from '../../api.js'
import Button from '../../components/Button.jsx'
import Confirm from '../../components/Confirm.jsx'
import IconButton from '../../components/IconButton.jsx'
import Saved from '../../components/Saved.jsx'
import useLoad from '../../components/useLoad.js'
import useSave from '../connections/useSave.js'
import Templates, { TemplateDialog } from './Templates.jsx'

export default function Announcements({ system, failed, reload }) {
  const on = system.settings.announce_channel
  const [text, setText] = useState('')
  const [asking, setAsking] = useState(false)
  const [removing, setRemoving] = useState(false)
  const [editing, setEditing] = useState(null) // the template in the dialog
  const [note, setNote] = useState('')
  const posts = useLoad('/announce', failed)
  const templates = useLoad('/announce/templates', failed)
  const [error, save] = useSave(failed, reload)
  const list = templates.data || []

  return <>
    <Saved title="Channel" ready={on !== ''} status={error}
      rows={[['Posts go to', on], ['Kind', on.startsWith('-') ? 'Private' : 'Public']]}
      actions={<IconButton icon="trash" danger label="Remove" of="announcements" onClick={() => setRemoving(true)} />}>
      {done => <Channel system={system} failed={failed} reload={reload} done={done} />}
    </Saved>
    {on && <>
      <form className="card" aria-label="New post" onSubmit={e => { e.preventDefault(); setNote(''); setAsking(true) }}>
        <h2>New post</h2>
        <label>Message<textarea rows={5} maxLength={3500} required value={text} onChange={e => setText(e.target.value)} /></label>
        <div className="actions">
          <Button type="submit" variant="primary">Post</Button>
          <Button disabled={!text.trim()} onClick={() => setEditing({ name: '', text })}>Save as template</Button>
        </div>
        <p role="status">{note}</p>
        <p className="muted">Agents post with a key from <a href="#/settings">Settings, Sethu keys</a>: send {'{"text": "…"}'} to <code>/api/v1/announce</code>. At most 20 a day.</p>
      </form>
      <Templates list={list} reload={templates.reload} failed={failed} onEdit={setEditing}
        onUse={words => { setText(words); setNote('Template added above.'); window.scrollTo({ top: 0, behavior: 'smooth' }) }} />
    </>}
    {posts.data?.map(post => <section className="card" aria-label="Last post" key={post.at + post.text}>
      <h2>Last post</h2>
      <p className="post">{post.text}</p>
      <small className="muted">{new Date(post.at).toLocaleString()} · {post.by}</small>
    </section>)}
    {removing && <Confirm title="Remove announcements?" label="Remove" failed={failed} onCancel={() => setRemoving(false)} onConfirm={async () => {
      await api('/announce', { method: 'DELETE' })
      setRemoving(false)
      await Promise.all([posts.reload(), templates.reload(), reload()])
    }}><p>The channel, your templates and the last post are deleted from the server. Messages already in Telegram stay.</p></Confirm>}
    {editing && <TemplateDialog start={editing} list={list} reload={templates.reload} failed={failed} onClose={() => setEditing(null)} />}
    {asking && <Confirm title={`Post to ${on}?`} label="Post" variant="primary" failed={failed} onCancel={() => setAsking(false)} onConfirm={async () => {
      await api('/announce', { method: 'POST', body: { text } })
      setAsking(false)
      setText('')
      setNote('Posted.')
      posts.reload()
    }}><p>Everyone in the channel will see it.</p></Confirm>}
  </>
}

function Channel({ system, failed, reload, done }) {
  const on = system.settings.announce_channel
  const [channel, setChannel] = useState(on)
  const [kind, setKind] = useState(on.startsWith('-') ? 'private' : 'public')
  const [found, setFound] = useState([])
  const [looking, setLooking] = useState('')
  const [error, save] = useSave(failed, reload)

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

  return <form onSubmit={e => { e.preventDefault(); save({ announce_channel: channel.trim() }, done) }}>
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
      <li>Press <b>Save</b>.</li>
    </ol>
    {kind === 'public'
      ? <label>Channel<input value={channel} onChange={e => setChannel(e.target.value)} placeholder="@yourchannel" required /></label>
      : <>
        <div className="actions"><Button onClick={find} disabled={!system.telegram_token_set}>Find my channel</Button></div>
        {found.length > 0 && <div className="actions">{found.map(c => <Button key={c.id} onClick={() => { setChannel(c.id); setFound([]); setLooking('') }}>{c.name}</Button>)}</div>}
        {looking && <p role="status">{looking}</p>}
        {channel && <p className="muted">Chosen: <code>{channel}</code></p>}
      </>}
    <div className="actions"><Button type="submit" variant="primary" disabled={!channel}>Save</Button></div>
    <p role="status">{error}</p>
  </form>
}
