import { useState } from 'react'
import ConfirmationDialog from './ConfirmationDialog.jsx'

// Confirm asks before something that cannot be undone, then does it.
export default function Confirm({ title, label = 'Delete', onCancel, onConfirm, failed, disabled, variant, children }) {
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function run() {
    setBusy(true)
    setError('')
    try {
      await onConfirm()
    } catch (failure) {
      setError(failed(failure))
      setBusy(false)
    }
  }

  return <ConfirmationDialog open title={title} confirmLabel={label} confirmVariant={variant} confirmDisabled={disabled}
    busy={busy} error={error} onCancel={onCancel} onConfirm={run}>
    {children}
  </ConfirmationDialog>
}
