// Ready-made webhooks. Each fills the form and says what to do at the sender.
const github = events => [
  'In the repository: Settings, Webhooks, Add webhook.',
  'Payload URL: the address. Content type: application/json.',
  'Secret: the secret shown after you save.',
  `Choose “Let me select individual events” and tick only ${events}.`,
]

export const presets = [
  { id: '', label: 'Blank' },
  { id: 'gh-release', label: 'GitHub: a release is published', name: 'releases', verify: 'signature', only_field: 'action', only_value: 'published',
    message: '{payload.repository.name} released {payload.release.tag_name}\n{payload.release.html_url}', steps: github('Releases') },
  { id: 'gh-push', label: 'GitHub: someone pushes', name: 'pushes', verify: 'signature', only_field: 'ref', only_value: '',
    message: '{payload.repository.name}: {payload.pusher.name} pushed to {payload.ref}\n{payload.head_commit.message}\n{payload.compare}', steps: github('Pushes') },
  { id: 'gh-failed', label: 'GitHub: a workflow fails', name: 'failed-builds', verify: 'signature', only_field: 'workflow_run.conclusion', only_value: 'failure',
    message: '{payload.repository.name}: {payload.workflow_run.name} failed on {payload.workflow_run.head_branch}\n{payload.workflow_run.html_url}', steps: github('Workflow runs') },
  { id: 'telegram', label: 'Telegram: a message to a bot', name: 'bot-messages', verify: 'telegram', only_field: 'message.text', only_value: '',
    message: '{payload.message.from.first_name}: {payload.message.text}', steps: ['Run the command shown after you save, with that bot’s token.', 'Use a different bot from the one Sethu sends with.'] },
]
