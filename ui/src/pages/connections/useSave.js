import { useState } from 'react'
import { api } from '../../api.js'

// Saves some of the settings; what is not sent stays as it is. A refusal is
// kept to show beside the form, which stays open.
export default function useSave(failed, reload) {
  const [error, setError] = useState('')
  async function save(body, done) {
    setError('')
    try {
      await api('/settings', { method: 'PATCH', body })
      await reload()
      done?.('Saved.')
    } catch (failure) {
      setError(failed(failure))
    }
  }
  return [error, save]
}
