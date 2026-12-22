// Where the help button goes: the page of the online guide that explains this screen.
const site = 'https://sethu.eknath.dev'

const tabs = {
  tables: '/guides/tables.html', store: '/guides/store.html', keys: '/guides/first-steps.html#keys',
  activity: '/guides/webhooks-and-cron.html', webhooks: '/guides/webhooks-and-cron.html', cron: '/guides/webhooks-and-cron.html',
  api: '/API.html',
}

export function helpFor([section, name, tab]) {
  if (section === 'connections') return site + ({ telegram: '/guides/telegram.html', ai: '/guides/ai.html', signin: '/guides/sign-in.html' }[name] || '/guides/')
  if (section === 'artifacts') return `${site}/guides/artifacts.html`
  if (section === 'scripts') return `${site}/guides/scripts.html`
  if (section === 'setup') return `${site}/guides/first-steps.html`
  if (section === 'projects' && name) return site + tabs[tab || 'activity']
  return `${site}/guides/`
}
