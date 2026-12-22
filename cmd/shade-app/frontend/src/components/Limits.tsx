import { useId } from 'react'
import { Segmented } from './Segmented'

const readyLimits = [2, 5, 8, 16, 32]
/** Creating with 0 leaves the limit to the server's default, set in the panel. */
export const serverDefaultLimit = 0

/** The limits to choose from: the ready-made ones and value, when it is another. Those below min are refused. */
export function limitOptions(value: number, min = 0, offerServerDefault = false) {
  const limits = new Set([...readyLimits, value])
  if (offerServerDefault) limits.add(serverDefaultLimit)
  return [...limits].sort((a, b) => a - b).map((n) => ({ value: n, disabled: n < min }))
}

/** "Limite de pessoas": a row of choices, labelled apart because a label around buttons clicks the first. */
export function Limits({
  value,
  min,
  offerServerDefault,
  onChange,
}: {
  value: number
  min?: number
  offerServerDefault?: boolean
  onChange: (n: number) => void
}) {
  const label = useId()
  return (
    <div className="flex flex-col gap-1.5">
      <span id={label} className="text-[13px] leading-[18px] text-muted-foreground">
        Limite de pessoas
      </span>
      <Segmented
        labelledBy={label}
        mono
        options={limitOptions(value, min, offerServerDefault).map((o) => ({
          ...o,
          label: o.value === serverDefaultLimit ? <span className="font-sans">Padrão</span> : o.value,
        }))}
        value={value}
        onChange={onChange}
      />
    </div>
  )
}
