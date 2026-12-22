import { useState } from 'react'
import { api } from '../../api.js'
import KeyList from '../../components/KeyList.jsx'
import Button from '../../components/Button.jsx'
import Confirm from '../../components/Confirm.jsx'
import Secret from '../../components/Secret.jsx'

const scopes = [
  ['data.read', 'Read table rows'], ['data.write', 'Write and delete table rows'],
  ['store.read', 'Read stored items'], ['store.write', 'Write and delete stored items'],
  ['events.read', 'Read events'], ['events.write', 'Replay and delete events'],
  ['jobs.read', 'List cron jobs'], ['jobs.run', 'Run a job'], ['ops.read', 'Read event counts'],
  ['ai.use', 'Ask the AI model (costs you money)'],
  ['announce.send', 'Post announcements to your channel'],
]

// Signing lets the project's apps check that an event came from this server.
function Signing({ path, on, failed, reload }) {
  const [asking, setAsking] = useState('')
  const [shown, setShown] = useState('')
  return <section className="card">
    <h2>Signing secret</h2>
    <p className="muted">{on ? 'Events sent on to your apps are signed with X-Sethu-Signature.' : 'Events sent on to your apps are not signed yet.'} The API page shows how an app checks it.</p>
    <div className="actions">
      <Button onClick={() => setAsking('new')}>{on ? 'Replace secret' : 'Create secret'}</Button>
      {on && <Button variant="text" onClick={() => setAsking('remove')}>Stop signing</Button>}
    </div>
    {asking && <Confirm title={asking === 'new' ? (on ? 'Replace the signing secret?' : 'Sign events?') : 'Stop signing?'}
      label={asking === 'new' ? 'Continue' : 'Stop'} variant={asking === 'new' ? 'primary' : undefined} failed={failed} onCancel={() => setAsking('')} onConfirm={async () => {
        const answer = await api(`${path}/signing-secret`, { method: asking === 'new' ? 'POST' : 'DELETE' })
        await reload()
        setAsking('')
        if (answer) setShown(answer.data.secret)
      }}><p>Apps that check the signature need the new state at the same time.</p></Confirm>}
    {shown && <Secret title="Signing secret" value={shown} onClose={() => setShown('')}><p className="muted">Give it to the app that receives the events.</p></Secret>}
  </section>
}

export default function Keys({ path, signing, failed, reload }) {
  return <>
    <Signing path={path} on={signing} failed={failed} reload={reload} />
    <KeyList base={`${path}/keys`} choices={scopes} initial={['data.read', 'data.write']} failed={failed}
      about="For your apps and scripts. A key works only inside this project." />
  </>
}
