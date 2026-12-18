import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode } from 'react'

// Sizes and variants follow the panel's components (panel/components/ui), so the app and the
// panel read as one product.

export function cn(...parts: (string | false | null | undefined)[]): string {
  return parts.filter(Boolean).join(' ')
}

/** The Eclipse mark, as build/brand/shade-mark.svg draws it. */
function Eclipse() {
  return (
    <svg viewBox="2 2 20 20">
      <circle cx="12" cy="12" r="8" fill="none" stroke="currentColor" strokeWidth="1.8" />
      <path d="M12 4a8 8 0 0 1 0 16a4.5 8 0 0 0 0-16z" fill="currentColor" />
    </svg>
  )
}

export function BrandMark({ className }: { className?: string }) {
  return (
    <span
      aria-hidden
      className={cn(
        'flex size-7 shrink-0 items-center justify-center rounded-md bg-foreground text-background [&_svg]:size-4',
        className,
      )}
    >
      <Eclipse />
    </span>
  )
}

type Variant = 'default' | 'outline' | 'ghost' | 'destructive'

const variants: Record<Variant, string> = {
  default: 'border-foreground bg-foreground text-background hover:bg-foreground/85',
  outline: 'border-border bg-background text-foreground hover:bg-muted',
  ghost: 'border-transparent bg-transparent text-muted-foreground hover:bg-muted hover:text-foreground',
  destructive: 'border-transparent bg-destructive/10 text-destructive hover:bg-destructive/20',
}

export function Button({
  variant = 'default',
  className,
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant }) {
  return (
    <button
      type="button"
      className={cn(
        'inline-flex h-8 shrink-0 items-center justify-center gap-1.5 whitespace-nowrap rounded-lg border px-2.5 text-sm font-medium transition-colors focus-visible:outline-2 disabled:pointer-events-none disabled:opacity-50 [&_svg]:size-4',
        variants[variant],
        className,
      )}
      {...props}
    />
  )
}

export function Input({ className, ...props }: InputHTMLAttributes<HTMLInputElement>) {
  return (
    <input
      className={cn(
        'h-9 w-full rounded-lg border border-input bg-background px-3 text-sm text-foreground placeholder:text-muted-foreground/70 focus:border-ring focus:outline-none',
        className,
      )}
      {...props}
    />
  )
}

export function Field({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return (
    <label className="flex flex-col gap-1.5">
      <span className="text-[13px] font-medium">{label}</span>
      {children}
      {hint && <span className="text-xs text-muted-foreground">{hint}</span>}
    </label>
  )
}

export function Card({ className, children }: { className?: string; children: ReactNode }) {
  return <div className={cn('rounded-xl border border-border bg-card', className)}>{children}</div>
}

/** The strip at the top of a card: its title and, on the right, its action. */
export function CardHeader({ title, action }: { title: ReactNode; action?: ReactNode }) {
  return (
    <div className="flex h-11 flex-none items-center justify-between gap-3 border-b border-border px-4">
      <h2 className="text-sm font-medium">{title}</h2>
      {action}
    </div>
  )
}

export type Tone ='success' | 'warning' | 'muted' | 'download' | 'destructive'

const tones: Record<Tone, string> = {
  success: 'bg-success',
  warning: 'bg-warning',
  muted: 'bg-muted-foreground/60',
  download: 'bg-download',
  destructive: 'bg-destructive',
}

/** A status dot; live ones pulse. */
export function Dot({ tone, live }: { tone: Tone; live?: boolean }) {
  return (
    <span className="relative inline-flex size-2 shrink-0">
      {live && <span className={cn('absolute inset-0 rounded-full opacity-60 animate-gv-ping', tones[tone])} />}
      <span className={cn('relative size-2 rounded-full', tones[tone])} />
    </span>
  )
}

export function Badge({ className, children }: { className?: string; children: ReactNode }) {
  return (
    <span
      className={cn(
        'inline-flex h-5 shrink-0 items-center gap-1 rounded-full bg-muted px-2 text-xs font-medium tabular-nums whitespace-nowrap',
        className,
      )}
    >
      {children}
    </span>
  )
}

/** A notice in the page: an icon, the text, and its action on the right. */
export function Alert({
  icon,
  tone = 'default',
  action,
  children,
}: {
  icon: ReactNode
  tone?: 'default' | 'destructive'
  action?: ReactNode
  children: ReactNode
}) {
  return (
    <div
      role="status"
      className={cn(
        'flex items-center gap-2.5 rounded-lg border border-border bg-card px-3 py-2.5 text-sm',
        tone === 'destructive' ? 'text-destructive' : 'text-foreground',
      )}
    >
      {icon}
      <div className={cn('flex-1', tone === 'default' && 'text-muted-foreground')}>{children}</div>
      {action}
    </div>
  )
}

export function Avatar({ name, dim, className }: { name: string; dim?: boolean; className?: string }) {
  return (
    <span
      aria-hidden
      className={cn(
        'inline-flex size-6 shrink-0 items-center justify-center rounded-full text-[10px] font-semibold shadow-[0_0_0_2px_var(--card)]',
        dim ? 'bg-muted text-muted-foreground' : 'bg-foreground text-background',
        className,
      )}
    >
      {(name.trim()[0] ?? '?').toUpperCase()}
    </span>
  )
}

export function Toggle({
  checked,
  onChange,
  label,
  disabled,
}: {
  checked: boolean
  onChange: (on: boolean) => void
  label: string
  disabled?: boolean
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={cn(
        'relative h-5 w-9 shrink-0 rounded-full border transition-colors disabled:opacity-50',
        checked ? 'border-foreground bg-foreground' : 'border-input bg-muted',
      )}
    >
      <span
        className={cn(
          'absolute left-0.5 top-0.5 size-3.5 rounded-full transition-[translate,background-color]',
          checked ? 'translate-x-4 bg-background' : 'bg-muted-foreground',
        )}
      />
    </button>
  )
}

export function ErrorText({ children }: { children: ReactNode }) {
  if (!children) return null
  return (
    <p role="alert" className="text-[13px] text-destructive">
      {children}
    </p>
  )
}
