'use client'

import { Minus, Plus } from 'lucide-react'
import type { ComponentProps } from 'react'
import { stepped } from './settings-draft'

export function NumberStepper({
  id,
  label,
  describedBy,
  value,
  limits,
  invalid,
  disabled,
  onChange,
}: {
  id: string
  label: string
  describedBy: string
  value: string
  limits: { min: number; max: number }
  invalid: boolean
  disabled: boolean
  onChange: (value: string) => void
}) {
  const name = label.toLowerCase()

  return (
    <div
      className={`inline-flex items-center overflow-hidden rounded-lg border bg-background focus-within:border-ring ${invalid ? 'border-destructive' : 'border-input'}`}
    >
      <StepButton
        aria-label={`Diminuir ${name}`}
        // Not `disabled`, which would drop the focus of who got here by the keyboard.
        aria-disabled={Number(value) === limits.min}
        disabled={disabled}
        onClick={() => onChange(stepped(value, -1, limits))}
      >
        <Minus className="size-3.5" />
      </StepButton>
      <input
        id={id}
        type="number"
        inputMode="numeric"
        min={limits.min}
        max={limits.max}
        value={value}
        disabled={disabled}
        aria-invalid={invalid}
        aria-describedby={describedBy}
        onChange={(event) => onChange(event.target.value)}
        className="h-[38px] w-[52px] [appearance:textfield] border-x bg-transparent text-center font-mono text-sm outline-none disabled:opacity-50 max-sm:h-11 max-sm:text-base [&::-webkit-inner-spin-button]:appearance-none [&::-webkit-outer-spin-button]:appearance-none"
      />
      <StepButton
        aria-label={`Aumentar ${name}`}
        aria-disabled={Number(value) === limits.max}
        disabled={disabled}
        onClick={() => onChange(stepped(value, 1, limits))}
      >
        <Plus className="size-3.5" />
      </StepButton>
    </div>
  )
}

function StepButton(props: ComponentProps<'button'>) {
  return (
    <button
      type="button"
      className="flex h-[38px] w-10 items-center justify-center outline-none hover:bg-[#141414] focus-visible:bg-border disabled:opacity-50 aria-disabled:opacity-40 max-sm:size-11"
      {...props}
    />
  )
}
