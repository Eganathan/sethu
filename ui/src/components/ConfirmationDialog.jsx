/* eslint-disable react/prop-types -- Shared acknowledgement UI; callers retain mutation ownership. */
import { useRef } from 'react'
import Dialog, { DialogActions } from './Dialog.jsx'
import Button from './Button.jsx'

export default function ConfirmationDialog({ open, title, children, onCancel, onConfirm, busy = false, confirmDisabled = false, cancelLabel = 'Cancel', confirmLabel = 'Confirm', workingLabel = 'Working…', cancelVariant = 'secondary', confirmVariant = 'danger', error, className = '' }) {
  const cancel = useRef(null)
  return <Dialog open={open} title={title} onDismiss={onCancel} busy={busy} showClose={false} initialFocusRef={cancel} className={className}
    actions={<DialogActions>
      <Button ref={cancel} variant={cancelVariant} disabled={busy} onClick={onCancel}>{cancelLabel}</Button>
      <Button variant={confirmVariant} disabled={busy || confirmDisabled} onClick={onConfirm}>{busy ? workingLabel : confirmLabel}</Button>
    </DialogActions>}>
    {children}
    {error && <p className="alert" role="alert">{error}</p>}
  </Dialog>
}
