import { useState } from 'react'
import Dialog, { DialogActions } from './Dialog.jsx'
import Button from './Button.jsx'

export function CopyButton({ text, label = 'Copy' }) {
  const [copied, setCopied] = useState(false)
  return <Button onClick={() => navigator.clipboard.writeText(text).then(() => setCopied(true))}>{copied ? 'Copied' : label}</Button>
}

// Something shown once. It closes only by the button, not by a stray key.
export default function Secret({ title, value, onClose, children }) {
  return <Dialog title={title}>
    <p><strong>Shown only once. Save it now.</strong></p>
    <pre>{value}</pre>
    {children}
    <DialogActions>
      <CopyButton text={value} />
      <Button variant="primary" onClick={onClose}>I have saved it</Button>
    </DialogActions>
  </Dialog>
}
