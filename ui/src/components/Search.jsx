import { useEffect, useRef, useState } from 'react'
import { search } from '../search.js'

export default function Search() {
  const [query, setQuery] = useState('')
  const [open, setOpen] = useState(false)
  const [marked, setMarked] = useState(0)
  const field = useRef(null)
  const hits = open ? search(query) : []

  // Going anywhere else closes the list.
  useEffect(() => {
    const close = () => { setQuery(''); setOpen(false) }
    window.addEventListener('hashchange', close)
    return () => window.removeEventListener('hashchange', close)
  }, [])

  // Ctrl or Cmd+K, or "/" outside a field, comes here.
  useEffect(() => {
    const keys = e => {
      const typing = /^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement?.tagName)
      if ((e.key === 'k' && (e.metaKey || e.ctrlKey)) || (e.key === '/' && !typing)) { e.preventDefault(); field.current.focus() }
    }
    window.addEventListener('keydown', keys)
    return () => window.removeEventListener('keydown', keys)
  }, [])

  function go(place) {
    window.location.hash = place.to
    setQuery('')
    setOpen(false)
    field.current.blur()
  }
  function keys(e) {
    if (e.key === 'Escape') { setOpen(false); field.current.blur() }
    else if (e.key === 'ArrowDown') { e.preventDefault(); setMarked(Math.min(marked + 1, hits.length - 1)) }
    else if (e.key === 'ArrowUp') { e.preventDefault(); setMarked(Math.max(marked - 1, 0)) }
    else if (e.key === 'Enter' && hits[marked]) go(hits[marked])
  }

  return <div className="search" onBlur={e => { if (!e.currentTarget.contains(e.relatedTarget)) setOpen(false) }}>
    <input ref={field} type="search" role="combobox" aria-label="Search" aria-expanded={open} aria-controls="found" autoComplete="off"
      aria-activedescendant={hits[marked] ? `found-${marked}` : undefined} placeholder="Search"
      value={query} onFocus={() => setOpen(true)} onKeyDown={keys} onChange={e => { setQuery(e.target.value); setMarked(0); setOpen(true) }} />
    {open && <ul id="found" role="listbox" className="found">
      {hits.map((place, i) => <li key={place.title}>
        <button type="button" id={`found-${i}`} role="option" aria-selected={i === marked} onMouseDown={e => e.preventDefault()} onClick={() => go(place)}>
          {place.title}
        </button>
      </li>)}
      {!hits.length && <li className="muted none">Nothing by that name.</li>}
    </ul>}
  </div>
}
