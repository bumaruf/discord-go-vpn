import { useId, type ComponentPropsWithRef, type ReactNode } from 'react'
import { cn } from './cn'

const sizes = {
  md: 'h-10 rounded-[10px] px-3 text-sm',
  lg: 'h-11 rounded-[10px] px-3.5 text-[15px]',
  code: 'h-13 rounded-xl px-3.5 text-center font-mono text-[22px] font-medium tracking-[0.18em]',
  digits: 'h-18 rounded-xl px-4 text-center font-mono text-4xl font-medium tracking-[0.5em] tabular-nums',
}

/**
 * A text input with its name, a hint and its error. An empty error keeps the line it will take, so
 * nothing moves when it comes. action sits beside the input: "Salvar".
 */
export function TextField({
  label,
  hint,
  error,
  size = 'lg',
  action,
  className,
  id,
  ...props
}: Omit<ComponentPropsWithRef<'input'>, 'size'> & {
  label: ReactNode
  hint?: ReactNode
  error?: string
  size?: keyof typeof sizes
  action?: ReactNode
}) {
  const own = useId()
  const input = id ?? own
  return (
    <div className="flex flex-col gap-1.5">
      <label htmlFor={input} className="text-[13px] leading-[18px] text-muted-foreground">
        {label}
      </label>
      {/* The shake is on the row: on the input itself, WebKitGTK stops painting its text. */}
      <div className={cn('flex gap-2', error && 'animate-shake')}>
        <input
          id={input}
          aria-invalid={!!error}
          aria-describedby={cn(hint ? `${own}-hint` : '', error !== undefined && `${own}-error`) || undefined}
          className={cn(
            'min-w-0 flex-1 border bg-black transition-colors placeholder:text-placeholder focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring',
            error ? 'border-danger-field' : 'border-line-control',
            sizes[size],
            className,
          )}
          {...props}
        />
        {action}
      </div>
      {hint && (
        <span id={`${own}-hint`} className="text-xs leading-4 text-faint">
          {hint}
        </span>
      )}
      {error !== undefined && (
        <span id={`${own}-error`} role="alert" className="min-h-[18px] text-[13px] leading-[18px] text-danger">
          {error}
        </span>
      )}
    </div>
  )
}
