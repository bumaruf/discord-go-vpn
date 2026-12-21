import { onSegmentKey, segmentTab, segmentTrack } from './segments'
import { cn } from './cn'

/** The id of a tab's button, for its panel's aria-labelledby. */
export const tabId = (panelId: string, value: string) => `${panelId}-${value}`

/** Tabs inside a screen, over one element with id panelId and role="tabpanel". */
export function Tabs<T extends string>({
  tabs,
  value,
  onChange,
  label,
  panelId,
}: {
  tabs: { value: T; label: string }[]
  value: T
  onChange: (value: T) => void
  label: string
  panelId: string
}) {
  return (
    <div role="tablist" aria-label={label} onKeyDown={onSegmentKey(tabs, value, onChange)} className={cn(segmentTrack, 'flex-none')}>
      {tabs.map((t) => (
        <button
          key={t.value}
          type="button"
          role="tab"
          id={tabId(panelId, t.value)}
          aria-selected={t.value === value}
          aria-controls={panelId}
          tabIndex={t.value === value ? 0 : -1}
          onClick={() => onChange(t.value)}
          className={cn('h-[34px] rounded-lg px-4 text-[13px] font-medium press', segmentTab(t.value === value))}
        >
          {t.label}
        </button>
      ))}
    </div>
  )
}
