import { useId, useState } from 'react'
import type { SwitchState } from './Switch'
import { cn } from './cn'

const looks: Record<SwitchState, { moon: string; ring: string }> = {
  off: { moon: '', ring: 'stroke-idle' },
  connecting: { moon: 'eclipsed', ring: 'stroke-faint' },
  on: { moon: 'eclipsed', ring: 'stroke-foreground' },
  error: { moon: '', ring: 'stroke-destructive' },
}

/** The brand's eclipse as the tunnel's state: covered while off, crescent once on. */
export function Eclipse({ state }: { state: SwitchState }) {
  const look = looks[state]
  const phase = usePhase(state)
  return (
    <span
      aria-hidden
      className="relative flex size-18 shrink-0 items-center justify-center rounded-full border border-line-medallion bg-[radial-gradient(circle_at_50%_26%,#181818,#0b0b0b_64%)] shadow-medallion"
    >
      <svg viewBox="0 0 24 24" className="size-11 overflow-visible">
        <circle
          cx="12"
          cy="12"
          r="11.2"
          fill="none"
          strokeWidth="0.5"
          className={cn('stroke-success transition-opacity duration-400 ease-out-soft', state !== 'on' && 'opacity-0')}
        />
        <Disc moon={cn('fill-[#0d0d0d]', look.moon, phase && 'animate-eclipse')} />
        <circle cx="12" cy="12" r="8" fill="none" strokeWidth="1.4" className={cn('transition-[stroke] duration-320 ease-out-soft', look.ring)} />
      </svg>
      {/* Its own element, so turning it moves a layer instead of repainting the eclipse. */}
      {state === 'connecting' && (
        <svg viewBox="0 0 24 24" className="absolute size-11 animate-turn overflow-visible">
          <circle cx="12" cy="12" r="11.2" fill="none" strokeWidth="0.7" strokeLinecap="round" strokeDasharray="9 62" className="stroke-warning" />
        </svg>
      )}
    </span>
  )
}

/**
 * Whether the moon plays its phase: from the first connection on, so one that takes less than the
 * phase doesn't cut it, and not on a reconnection, which would cover the crescent again.
 */
function usePhase(state: SwitchState): boolean {
  const [last, setLast] = useState(state)
  const [playing, setPlaying] = useState(state === 'connecting')
  if (state !== last) {
    setLast(state)
    if (state !== 'on') setPlaying(state === 'connecting' && last !== 'on')
  }
  return playing
}

/** The eclipse as the product's sign, which plays its phase once as it appears. */
export function EclipseSign({ className = 'size-13' }: { className?: string }) {
  return (
    <svg role="img" aria-label="Shade" viewBox="0 0 24 24" className={cn('shrink-0', className)}>
      <Disc moon="fill-background eclipsed animate-eclipse-intro" />
      <circle cx="12" cy="12" r="8" fill="none" strokeWidth="1.5" className="stroke-foreground" />
    </svg>
  )
}

/** The brand's mark as build/brand/shade-mark.svg draws it, in the current color on a 24-unit square. */
export function EclipseMark() {
  return (
    <>
      <circle cx="12" cy="12" r="8" fill="none" stroke="currentColor" strokeWidth="1.8" />
      <path d="M12 4a8 8 0 0 1 0 16a4.5 8 0 0 0 0-16z" fill="currentColor" />
    </>
  )
}

function Disc({ moon }: { moon: string }) {
  const clip = useId()
  return (
    <>
      <clipPath id={clip}>
        <circle cx="12" cy="12" r="7.95" />
      </clipPath>
      <g clipPath={`url(#${clip})`}>
        <circle cx="12" cy="12" r="8" className="fill-foreground" />
        <circle cx="12" cy="12" r="8.3" className={cn('transition-transform duration-400 ease-out-soft', moon)} />
      </g>
    </>
  )
}
