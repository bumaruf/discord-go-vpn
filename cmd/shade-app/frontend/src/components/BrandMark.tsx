import { EclipseMark } from './Eclipse'

/** The product's mark on a light tile, as in the app's icon. */
export function BrandMark() {
  return (
    <span
      aria-hidden
      className="flex size-6 shrink-0 items-center justify-center rounded-[7px] bg-foreground text-background shadow-[inset_0_-1px_0_rgb(0_0_0/0.25)]"
    >
      <svg viewBox="2 2 20 20" className="size-[12.5px]">
        <EclipseMark />
      </svg>
    </span>
  )
}
