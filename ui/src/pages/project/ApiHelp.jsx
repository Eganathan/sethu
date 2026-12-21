import { useState } from 'react'
import { download } from '../../api.js'
import Button from '../../components/Button.jsx'
import { CopyButton } from '../../components/Secret.jsx'
import { access } from './access.js'

const sample = f => f.type === 'integer' ? 1 : f.type === 'boolean' ? true : f.type === 'decimal' ? '12.50'
  : f.type === 'date' ? '2026-12-21' : f.type === 'datetime' ? '2026-12-21T09:30:00Z' : f.type === 'email' ? 'a@example.com'
    : f.type === 'choice' ? f.choices[0] : f.type === 'json' ? {} : 'text'

export default function ApiHelp({ path, project, table, latest, failed }) {
  const [message, setMessage] = useState('')
  const url = `${window.location.origin}/api/v${latest.version}/${project}/${table.name}`
  const body = JSON.stringify(Object.fromEntries(latest.fields.map(f => [f.name, sample(f)])))
  const filter = latest.fields.find(f => f.filterable)
  const sort = latest.fields.find(f => f.sortable)
  const query = [filter && `filter.${filter.name}=${encodeURIComponent(sample(filter))}`, sort && `sort=-${sort.name}`,
    latest.fields.some(f => f.searchable) && 'search=word', 'page_size=20'].filter(Boolean).join('&')
  const key = '-H "X-API-Key: $KEY"'
  const examples = `# Create
curl -X POST ${url} ${key} \\
  -H "Idempotency-Key: once-1" -d '${body.replaceAll("'", "'\\''")}'

# List
curl "${url}?${query}" ${key}

# Read, change, delete
curl ${url}/ID ${key}
curl -X PATCH ${url}/ID ${key} -H 'If-Match: "r1"' -d '{}'
curl -X DELETE ${url}/ID ${key}`
  const app = table.access === 'personal' || table.access === 'shared'
    ? `// In a web app, with Firebase sign-in
const token = await auth.currentUser.getIdToken()
await fetch('${url}', { headers: { Authorization: \`Bearer \${token}\` } })`
    : table.access === 'public' ? `// Anyone, no sign-in\nawait fetch('${url}')` : ''

  return <>
    <section className="card">
      <p className={table.access === 'public' ? 'warn' : 'muted'}>{access[table.access].text}</p>
      <p><code>{url}</code> <CopyButton text={url} label="Copy address" /></p>
    </section>
    <section className="card">
      <h2>From a server or script</h2>
      <p className="muted">Make a key with data.read and data.write on the <a href={`#/projects/${project}/keys`}>Keys</a> tab.</p>
      <pre>{examples}</pre>
      <CopyButton text={examples} />
    </section>
    {app && <section className="card">
      <h2>From a website</h2>
      <p className="muted">List the site under Allowed websites in <a href="#/settings">Settings</a>.</p>
      <pre>{app}</pre>
    </section>}
    <p className="muted">Fields, answers and errors for every address are on the project’s <a href={`#/projects/${project}/api`}>API</a> page.</p>
    <Button onClick={async () => {
      try {
        setMessage(`Saved ${await download(`${path}/openapi.json`, `${project}-openapi.json`)}`)
      } catch (failure) {
        setMessage(failed(failure))
      }
    }}>Download OpenAPI description</Button>
    <p role="status">{message}</p>
  </>
}
