import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode } from 'react'

export function cn(...parts: (string | false | null | undefined)[]): string {
  return parts.filter(Boolean).join(' ')
}

/** The Eclipse mark (brand/shade): a ring with its right half shaded. */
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

type Variant = 'primary' | 'secondary' | 'ghost' | 'danger'

const variants: Record<Variant, string> = {
  primary: 'bg-foreground text-background border-foreground hover:bg-foreground/90',
  secondary: 'bg-card text-foreground border-border hover:bg-accent',
  ghost: 'bg-transparent text-muted-foreground border-transparent hover:text-foreground hover:bg-accent',
  danger: 'bg-transparent text-destructive border-border hover:bg-destructive/10',
}

export function Button({
  variant = 'secondary',
  className,
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant }) {
  return (
    <button
      type="button"
      className={cn(
        'inline-flex h-9 items-center justify-center gap-2 whitespace-nowrap rounded-lg border px-3.5 text-sm font-medium transition-colors focus-visible:outline-2 disabled:pointer-events-none disabled:opacity-50 [&_svg]:size-4',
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
        'h-10 w-full rounded-lg border border-input bg-card px-3 text-sm text-foreground placeholder:text-muted-foreground/70 focus:border-ring focus:outline-none',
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
  return <div className={cn('rounded-2xl border border-border bg-card', className)}>{children}</div>
}

type Tone = 'success' | 'warning' | 'muted' | 'download' | 'destructive'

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

export function Avatar({ name, dim, className }: { name: string; dim?: boolean; className?: string }) {
  return (
    <span
      aria-hidden
      className={cn(
        'inline-flex size-7 shrink-0 items-center justify-center rounded-full text-[11px] font-semibold shadow-[0_0_0_2px_#000]',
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

/** The blue glow drifting behind the screens. */
export function Aurora({ className }: { className?: string }) {
  return (
    <div
      aria-hidden
      className={cn(
        'pointer-events-none absolute size-[560px] rounded-full bg-[radial-gradient(closest-side,var(--download),transparent)] opacity-20 animate-gv-drift',
        className,
      )}
    />
  )
}

/** The faint grid at the top of every screen. */
export function Grid() {
  return (
    <div
      aria-hidden
      className="pointer-events-none absolute inset-0 opacity-50 [background-image:linear-gradient(rgba(255,255,255,.035)_1px,transparent_1px),linear-gradient(90deg,rgba(255,255,255,.035)_1px,transparent_1px)] [background-size:48px_48px] [mask-image:radial-gradient(ellipse_at_50%_0%,#000_30%,transparent_75%)]"
    />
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
