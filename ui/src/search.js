// Finds a screen or a setting by what someone would call it. Each has a title
// and other words for it; every word typed must match one of them, by its
// start, its middle or one typing slip.
export const places = [
  ['#/', 'Projects', 'home new project create tables store webhooks cron keys'],
  ['#/scripts', 'Scripts', 'code run shell handler'],
  ['#/connections', 'Connections', 'integrations services plug'],
  ['#/connections/telegram', 'Telegram', 'bot token chat messages alerts notifications commands'],
  ['#/connections/ai', 'AI model', 'gemini api key llm google ask decision limit'],
  ['#/connections/signin', 'Sign-in for your sites', 'firebase login auth users allowed websites cors origin'],
  ['#/artifacts', 'Artifacts', 'extensions add-ons extras install'],
  ['#/artifacts/announce', 'Announcements', 'post announce broadcast channel subscribers publish release'],
  ['#/artifacts/signin-code', 'Sign-in code', '2fa two factor totp otp verification login security telegram'],
  ['#/health', 'Health', 'status memory cpu disk traffic usage version'],
  ['#/settings', 'Settings', 'preferences configuration'],
  ['#/settings', 'Backup', 'export download restore data passphrase'],
  ['#/settings', 'Sethu keys', 'api key agent token access ai announce'],
  ['#/settings', 'Owner key', 'password replace rotate security'],
  ['#/settings', 'Time zone', 'clock dates schedule'],
  ['#/settings', 'API domain', 'short address url hostname'],
  ['#/settings', 'Blocked addresses', 'ip ban firewall proxy security'],
  ['#/settings', 'Limits', 'retention quota rate requests storage events days'],
  ['#/settings', 'Theme', 'dark light appearance colour'],
  ['#/settings', 'Sign out', 'log out leave'],
  ['#/setup', 'Setup checklist', 'start install first steps https'],
].map(([to, title, words]) => ({ to, title, words: `${title} ${words}`.toLowerCase().split(/[\s-]+/) }))

// Whether two words differ by at most one letter added, dropped, changed or swapped.
function oneSlip(a, b) {
  if (Math.abs(a.length - b.length) > 1) return false
  let i = 0
  while (i < a.length && a[i] === b[i]) i++
  return a.slice(i + 1) === b.slice(i + 1) || a.slice(i) === b.slice(i + 1) || a.slice(i + 1) === b.slice(i) ||
    (a[i] === b[i + 1] && a[i + 1] === b[i] && a.slice(i + 2) === b.slice(i + 2))
}

function score(word, { title, words }) {
  if (title.toLowerCase().startsWith(word)) return 4
  if (words.some(w => w.startsWith(word))) return 3
  if (word.length > 2 && words.some(w => w.includes(word))) return 2
  if (word.length > 3 && words.some(w => oneSlip(word, w) || oneSlip(word, w.slice(0, word.length)))) return 1
  return 0
}

export function search(query) {
  const asked = query.toLowerCase().split(/\s+/).filter(Boolean)
  if (!asked.length) return places.slice(0, 8)
  return places
    .map(place => [place, asked.map(word => score(word, place))])
    .filter(([, each]) => each.every(Boolean))
    .sort((a, b) => b[1].reduce((x, y) => x + y) - a[1].reduce((x, y) => x + y))
    .slice(0, 8)
    .map(([place]) => place)
}
