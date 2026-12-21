import { useState } from 'react'
import Dialog, { DialogActions } from './Dialog.jsx'
import Button from './Button.jsx'

// A dialog with a form: it shows what the server refused and stays open.
export default function FormDialog({ title, submitLabel = 'Save', onClose, onSubmit, failed, children }) {
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(event) {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      await onSubmit()
    } catch (failure) {
      setError(failed(failure))
      setBusy(false)
    }
  }

  return <Dialog title={title} onDismiss={onClose} busy={busy}>
    <form onSubmit={submit}>
      {children}
      {error && <p className="alert" role="alert">{error}</p>}
      <DialogActions>
        <Button disabled={busy} onClick={onClose}>Cancel</Button>
        <Button type="submit" variant="primary" disabled={busy}>{busy ? 'Working…' : submitLabel}</Button>
      </DialogActions>
    </form>
  </Dialog>
}
