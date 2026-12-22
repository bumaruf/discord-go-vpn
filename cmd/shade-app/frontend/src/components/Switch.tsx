import { cn } from './cn'

export type SwitchState = 'off' | 'connecting' | 'on' | 'error'

/** Which way the switch reads: connecting is already on, and a failure is off. */
export function switchedOn(state: SwitchState): boolean {
  return state === 'on' || state === 'connecting'
}

const looks: Record<SwitchState, { track: string; knob: string }> = {
  off: { track: 'border-input bg-surface-raised', knob: 'bg-faint' },
  connecting: { track: 'border-warning/42 bg-warning/16', knob: 'bg-warning' },
  on: { track: 'border-success bg-success', knob: 'bg-success-ink' },
  error: { track: 'border-destructive/42 bg-surface-raised', knob: 'bg-destructive' },
}

/**
 * A switch for one thing that turns on. It names that thing (label, or labelledBy when its name is
 * on screen); the words for connecting and for an error go beside it, in the element describedBy.
 */
export function Switch({
  state,
  onChange,
  disabled,
  describedBy,
  ...name
}: {
  state: SwitchState
  onChange: (on: boolean) => void
  disabled?: boolean
  describedBy?: string
} & ({ label: string } | { labelledBy: string })) {
  const on = switchedOn(state)
  return (
    <button
      type="button"
      role="switch"
      aria-checked={on}
      aria-label={'label' in name ? name.label : undefined}
      aria-labelledby={'labelledBy' in name ? name.labelledBy : undefined}
      aria-describedby={describedBy}
      disabled={disabled}
      onClick={() => onChange(!on)}
      className="flex h-11 w-15 shrink-0 items-center justify-center rounded-xl press disabled:opacity-50"
    >
      <span
        aria-hidden
        className={cn('relative h-7 w-12 rounded-full border transition-colors duration-240 ease-out-soft', looks[state].track)}
      >
        <span
          className={cn(
            'absolute top-[3px] left-[3px] size-5 rounded-full shadow-[0_1px_3px_rgb(0_0_0/0.5)] transition-[translate,background-color] duration-260 ease-spring',
            on && 'translate-x-5',
            looks[state].knob,
          )}
        />
      </span>
    </button>
  )
}
