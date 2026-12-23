import type { ComponentPropsWithRef } from 'react'
import { cn } from './cn'
import { useTip } from './Tip'

const variants = {
  primary: 'border-transparent bg-foreground text-black enabled:hover:bg-white disabled:bg-muted aria-disabled:bg-muted!',
  outline: 'border-line-control bg-black text-foreground enabled:hover:border-line-hover enabled:hover:bg-surface-hover',
  ghost: 'border-transparent bg-transparent text-foreground enabled:hover:bg-surface-hover',
  danger: 'border-transparent bg-transparent text-danger enabled:hover:bg-destructive/12',
  'danger-outline': 'border-danger-line bg-transparent text-danger enabled:hover:bg-destructive/12',
  'danger-solid': 'border-transparent bg-destructive text-danger-ink enabled:hover:bg-danger-hover disabled:bg-muted aria-disabled:bg-muted!',
}

const sizes = {
  xs: 'h-[34px] rounded-lg px-2.5 text-[13px] [&_svg]:size-3.5',
  sm: 'h-9 rounded-[10px] px-3 text-[13px] [&_svg]:size-[15px]',
  md: 'h-10 rounded-[10px] px-4 text-sm [&_svg]:size-[15px]',
  lg: 'h-11 rounded-[10px] px-4 text-[15px] [&_svg]:size-4',
}

const base =
  'inline-flex shrink-0 items-center justify-center gap-2 border font-medium whitespace-nowrap press disabled:text-disabled aria-disabled:text-disabled'

/** busy refuses the clicks while what it did is on its way, and keeps the focus, which disabling it would lose. */
export function Button({
  variant = 'primary',
  size = 'md',
  busy = false,
  onClick,
  className,
  ...props
}: ComponentPropsWithRef<'button'> & { variant?: keyof typeof variants; size?: keyof typeof sizes; busy?: boolean }) {
  return (
    <button
      type="button"
      aria-disabled={busy || undefined}
      onClick={busy ? (e) => e.preventDefault() : onClick}
      className={cn(base, variants[variant], sizes[size], className)}
      {...props}
    />
  )
}

const iconVariants = {
  outline: variants.outline,
  ghost: 'border-transparent bg-transparent text-muted-foreground enabled:hover:bg-surface-hover enabled:hover:text-foreground',
}

const iconSizes = {
  sm: 'size-9 rounded-[9px] [&_svg]:size-[15px]',
  md: 'size-10 rounded-[10px] [&_svg]:size-4',
}

/** A button that is only its icon: label is what a screen reader says and the tip shows, unless tip says it shorter. */
export function IconButton({
  label,
  tip = label,
  variant = 'ghost',
  size = 'sm',
  className,
  children,
  ...props
}: ComponentPropsWithRef<'button'> & {
  label: string
  tip?: string
  variant?: keyof typeof iconVariants
  size?: keyof typeof iconSizes
}) {
  const named = useTip(tip)
  return (
    <button
      type="button"
      aria-label={label}
      className={cn(base, iconVariants[variant], iconSizes[size], className)}
      {...named.on}
      {...props}
    >
      {children}
      {named.tip}
    </button>
  )
}
