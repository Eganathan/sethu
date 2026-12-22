import { useState } from 'react'
import Button from '../../components/Button.jsx'
import Saved from '../../components/Saved.jsx'
import useSave from './useSave.js'

export default function SignInSites({ system, failed, reload }) {
  const { firebase_project: firebase, allowed_sites: sites } = system.settings

  return <Saved title="Firebase" ready={firebase !== '' || sites.length > 0}
    about="One Firebase project serves every site. Sethu checks its sign-in tokens; anyone with an account in it counts as signed in, on any of your sites."
    rows={[['Project ID', firebase], ['Allowed websites', sites.join(', ')]]}>
    {done => <Sites system={system} failed={failed} reload={reload} done={done} />}
  </Saved>
}

function Sites({ system, failed, reload, done }) {
  const [firebase, setFirebase] = useState(system.settings.firebase_project)
  const [sites, setSites] = useState(system.settings.allowed_sites.join('\n'))
  const [error, save] = useSave(failed, reload)

  return <form onSubmit={e => { e.preventDefault(); save({ firebase_project: firebase.trim(), allowed_sites: sites.split('\n') }, done) }}>
    <label>Firebase project ID<input value={firebase} onChange={e => setFirebase(e.target.value)} placeholder="my-project-id" /></label>
    <label>Allowed websites, one on each line
      <textarea rows={4} value={sites} onChange={e => setSites(e.target.value)} placeholder={'example.com\n*.example.com\nhttp://localhost:3000'} />
      <small className="muted">Pages on these sites may call your tables. This does not stop scripts: keys and sign-in protect the data.</small>
    </label>
    <div className="actions"><Button type="submit" variant="primary">Save</Button></div>
    <p role="status">{error}</p>
  </form>
}
