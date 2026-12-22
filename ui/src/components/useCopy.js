import { useState } from 'react'

export default function useCopy(text) {
  const [copied, setCopied] = useState(false)
  return [copied, () => navigator.clipboard.writeText(text).then(() => setCopied(true))]
}
