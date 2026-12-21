// The owner key lives only in this tab: closing it signs out.
const STORE = 'sethu-key'

export const getKey = () => sessionStorage.getItem(STORE) || ''
export const setKey = key => key ? sessionStorage.setItem(STORE, key) : sessionStorage.removeItem(STORE)

export class ApiError extends Error {
  constructor(status, code, message, details) {
    super(message)
    this.status = status
    this.code = code
    this.details = details
  }
}

// root is '/api' for table addresses, which carry their own version.
export async function api(path, { method = 'GET', body, key = getKey(), signal, root = '/api/v1' } = {}) {
  const response = await fetch(root + path, {
    method, signal, cache: 'no-store',
    headers: { 'X-API-Key': key, ...(body ? { 'Content-Type': 'application/json' } : {}) },
    body: body ? JSON.stringify(body) : undefined,
  })
  if (response.status === 204) return null
  const answer = await response.json().catch(() => null)
  if (!response.ok) {
    throw new ApiError(response.status, answer?.error?.code, answer?.error?.message || `The server answered ${response.status}.`, answer?.error?.details)
  }
  return answer
}

// download saves a file the server sends; a plain link could not carry the key.
// path may already start with a project's address; fallback names the file.
export async function download(path, fallback = 'sethu-backup.tar.gz') {
  const response = await fetch('/api/v1' + path, { headers: { 'X-API-Key': getKey() }, cache: 'no-store' })
  if (!response.ok) throw new ApiError(response.status, '', `The server answered ${response.status}.`)
  const name = response.headers.get('Content-Disposition')?.match(/filename="([^"]+)"/)?.[1] || fallback
  const link = document.createElement('a')
  link.href = URL.createObjectURL(await response.blob())
  link.download = name
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 1000)
  return name
}
