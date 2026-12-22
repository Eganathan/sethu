import { useState } from 'react'
import { api } from '../../api.js'

// Saves some of the settings; what is not sent stays as it is.
export default function useSave(failed, reload) {
  const [message, setMessage] = useState('')
  async function save(event, body, after) {
    event.preventDefault()
    setMessage('')
    try {
      const { data } = await api('/settings', { method: 'PATCH', body })
      after?.(data)
      await reload()
      setMessage('Saved.')
    } catch (failure) {
      setMessage(failed(failure))
    }
  }
  return [message, save]
}
