import { Menu } from '@base-ui/react/menu'
import { Check } from 'lucide-react'
import type { ComponentProps, JSX, ReactNode } from 'react'
import { cn } from 'cn'

// A dropdown menu on the base-ui Menu: it floats above the page, so it is one of the few places
// with a shadow (UI-09). Items keep the global focus ring and shift one surface level when
// highlighted (UI-11), and meet the target size of UI-13.
const ITEM =
  'flex min-h-6 cursor-default select-none items-center gap-2 rounded-sm px-2 py-1 text-xs text-on-surface data-highlighted:bg-surface-container-high data-disabled:text-on-surface-variant pointer-coarse:min-h-11'

export const DropdownMenu = Menu.Root

export const DropdownMenuTrigger = Menu.Trigger

export function DropdownMenuContent({ className, children, ...props }: ComponentProps<typeof Menu.Popup>): JSX.Element {
  return (
    <Menu.Portal>
      <Menu.Positioner className="z-50" sideOffset={4} align="start">
        <Menu.Popup
          className={cn(
            'max-h-80 min-w-56 overflow-y-auto rounded-md border border-outline-variant bg-surface-raised p-1 text-on-surface shadow-md outline-none',
            className,
          )}
          {...props}
        >
          {children}
        </Menu.Popup>
      </Menu.Positioner>
    </Menu.Portal>
  )
}

export function DropdownMenuItem({ className, ...props }: ComponentProps<typeof Menu.Item>): JSX.Element {
  return <Menu.Item className={cn(ITEM, className)} {...props} />
}

// A checkbox item: the check sits in a fixed slot, so the labels line up whether or not it is on.
export function DropdownMenuCheckboxItem({
  className,
  children,
  ...props
}: ComponentProps<typeof Menu.CheckboxItem> & { children: ReactNode }): JSX.Element {
  return (
    <Menu.CheckboxItem className={cn(ITEM, className)} {...props}>
      <span aria-hidden className="inline-flex size-3 shrink-0 items-center justify-center">
        <Menu.CheckboxItemIndicator>
          <Check className="size-3" />
        </Menu.CheckboxItemIndicator>
      </span>
      {children}
    </Menu.CheckboxItem>
  )
}

export function DropdownMenuSeparator({ className, ...props }: ComponentProps<typeof Menu.Separator>): JSX.Element {
  return <Menu.Separator className={cn('my-1 h-px bg-outline-variant', className)} {...props} />
}
