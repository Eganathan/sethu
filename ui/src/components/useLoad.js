import { useCallback, useEffect, useState } from 'react'
import { api } from '../api.js'

// useLoad reads an address and gives a way to read it again.
export default function useLoad(path, failed) {
  const [state, setState] = useState({ path, answer: null, error: '' })
  const reload = useCallback(async () => {
    try {
      const answer = await api(path)
      setState({ path, answer, error: '' })
    } catch (failure) {
      setState({ path, answer: null, error: failed(failure) })
    }
  }, [path, failed])
  useEffect(() => { reload() }, [reload])
  // Never show one address's answer under another.
  const current = state.path === path
  return { answer: current ? state.answer : null, data: current ? state.answer?.data : undefined, error: current ? state.error : '', reload }
}
