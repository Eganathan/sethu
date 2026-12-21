/* eslint-disable react/prop-types -- Shared native dialog; features own requests and permissions. */
import { useEffect, useId, useRef } from 'react'
import Button from './Button.jsx'
import './Dialog.css'

export function DialogActions({ children, className = '' }) {
  return <div className={['dialog-actions', className].filter(Boolean).join(' ')}>{children}</div>
}

export default function Dialog({ open = true, title, children, actions, onDismiss, busy = false, showClose = true, closeLabel = 'Close dialog', className = '', initialFocusRef }) {
  const dialog = useRef(null)
  const titleId = useId()

  useEffect(() => {
    if (!open || !dialog.current) return
    const element = dialog.current
    const trigger = document.activeElement
    if (!element.open) element.showModal()
    initialFocusRef?.current?.focus()
    return () => {
      if (element.open) element.close()
      if (trigger?.isConnected && !element.contains(trigger)) trigger.focus({ preventScroll: true })
    }
  }, [open, initialFocusRef])

  if (!open) return null
  return <dialog ref={dialog} className={['modal', 'console-dialog', className].filter(Boolean).join(' ')} aria-labelledby={titleId} aria-busy={busy || undefined}
    onCancel={event => { event.preventDefault(); if (!busy) onDismiss?.() }}>
    {showClose && onDismiss && <Button variant="text" className="modal-close dialog-close" aria-label={closeLabel} disabled={busy} onClick={onDismiss}>×</Button>}
    <h2 id={titleId}>{title}</h2>
    {children}
    {actions}
  </dialog>
}
