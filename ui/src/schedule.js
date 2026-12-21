// Common schedules, chosen without writing cron. Anything else is "custom".
export const days = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']
const two = n => String(n).padStart(2, '0')

export function read(expression) {
  const parts = expression.trim().split(/\s+/)
  const [minute, hour, day, month, weekday] = parts
  const number = v => /^\d+$/.test(v)
  const base = { kind: 'custom', every: 15, time: '09:00', weekday: 1, day: 1 }
  if (parts.length !== 5 || month !== '*') return base
  if (/^\*\/\d+$/.test(minute) && hour === '*' && day === '*' && weekday === '*') return { ...base, kind: 'minutes', every: Number(minute.slice(2)) }
  if (!number(minute) || !number(hour)) return base
  const at = { ...base, time: `${two(hour)}:${two(minute)}` }
  if (day === '*' && weekday === '*') return { ...at, kind: 'daily' }
  if (day === '*' && number(weekday)) return { ...at, kind: 'weekly', weekday: Number(weekday) % 7 }
  if (number(day) && weekday === '*') return { ...at, kind: 'monthly', day: Number(day) }
  return base
}

export function write(s) {
  if (s.kind === 'minutes') return `*/${s.every} * * * *`
  const [hour, minute] = s.time.split(':').map(Number)
  if (s.kind === 'daily') return `${minute} ${hour} * * *`
  if (s.kind === 'weekly') return `${minute} ${hour} * * ${s.weekday}`
  return `${minute} ${hour} ${s.day} * *`
}

export function describe(expression, zone) {
  const s = read(expression)
  const where = zone ? ` (${zone})` : ' (UTC)'
  if (s.kind === 'minutes') return `Every ${s.every} minutes`
  if (s.kind === 'daily') return `Every day at ${s.time}${where}`
  if (s.kind === 'weekly') return `${days[s.weekday]}s at ${s.time}${where}`
  if (s.kind === 'monthly') return `Day ${s.day} of each month at ${s.time}${where}`
  return `${expression}${where}`
}

// Browsers still report some places by their old names.
const renamed = { 'Asia/Calcutta': 'Asia/Kolkata', 'Asia/Katmandu': 'Asia/Kathmandu', 'Asia/Saigon': 'Asia/Ho_Chi_Minh', 'Europe/Kiev': 'Europe/Kyiv' }
const current = zone => renamed[zone] || zone

// zones lists the choices; keep is one already saved, listed even if unknown here.
export const zones = keep => [...new Set(['', ...(Intl.supportedValuesOf?.('timeZone') || []).map(current), ...(keep ? [keep] : [])])]
export const myZone = () => current(Intl.DateTimeFormat().resolvedOptions().timeZone)
