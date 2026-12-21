const variants = { primary: 'primary', secondary: 'secondary', danger: 'danger-button', text: 'text-button' }

export default function Button({ variant = 'secondary', type = 'button', className = '', children, ...props }) {
  return <button {...props} type={type} className={[variants[variant] || variants.secondary, className].filter(Boolean).join(' ')}>{children}</button>
}
