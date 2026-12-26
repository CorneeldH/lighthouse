import { type JSX, useState } from 'react'
import { TONAL } from './buttonStyles'

// A command in a code block with a button that copies it; a failed copy says so, so the reader
// selects the command by hand.
export function CopyCommand({ text }: { text: string }): JSX.Element {
  const [copied, setCopied] = useState<'' | 'Copied' | 'Copy failed: select the command'>('')
  const copy = () => {
    navigator.clipboard.writeText(text).then(
      () => setCopied('Copied'),
      () => setCopied('Copy failed: select the command'),
    )
  }
  return (
    <div className="flex flex-wrap items-center gap-2">
      <code className="break-all rounded bg-surface-container px-1 text-on-surface">{text}</code>
      <button type="button" className={TONAL} onClick={copy}>
        Copy command
      </button>
      <span role="status" className="text-xs text-on-surface-variant">
        {copied}
      </span>
    </div>
  )
}
