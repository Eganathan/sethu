// Buttons that are only an icon, named for screen readers and on hover.
const icons = {
  sun: <><circle cx="12" cy="12" r="4" /><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" /></>,
  moon: <path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z" />,
  help: <><circle cx="12" cy="12" r="9" /><path d="M9.5 9.5a2.5 2.5 0 0 1 5 .2c0 1.7-2.5 2-2.5 3.8M12 17h.01" /></>,
  logout: <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9" />,
}

// With href it is a link that opens in a new tab.
export default function IconButton({ icon, label, onClick, href }) {
  const drawing = <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    {icons[icon]}
  </svg>
  if (href) return <a className="icon-button" href={href} target="_blank" rel="noreferrer" aria-label={label} title={label}>{drawing}</a>
  return <button type="button" className="icon-button" aria-label={label} title={label} onClick={onClick}>{drawing}</button>
}
