import { useEffect, useId, useRef, useState } from 'react'
import { QRCodeSVG } from 'qrcode.react'
import { CheckIcon, CopyIcon, QrIcon } from './Icons'

export function ShareControls({ pollUrl, title }) {
  const [copied, setCopied] = useState(false)
  const [copyError, setCopyError] = useState('')
  const dialogRef = useRef(null)
  const titleId = useId()

  useEffect(() => {
    const dialog = dialogRef.current
    if (!dialog || 'closedBy' in HTMLDialogElement.prototype) return undefined

    let pressedOutside = false
    const isOutside = (event) => {
      const rect = dialog.getBoundingClientRect()
      return event.clientX < rect.left || event.clientX > rect.right || event.clientY < rect.top || event.clientY > rect.bottom
    }
    const onPointerDown = (event) => {
      pressedOutside = isOutside(event)
    }
    const onPointerUp = (event) => {
      if (pressedOutside && isOutside(event)) dialog.close()
    }

    dialog.addEventListener('pointerdown', onPointerDown)
    dialog.addEventListener('pointerup', onPointerUp)
    return () => {
      dialog.removeEventListener('pointerdown', onPointerDown)
      dialog.removeEventListener('pointerup', onPointerUp)
    }
  }, [])

  const handleCopy = async () => {
    setCopyError('')
    try {
      await navigator.clipboard.writeText(pollUrl)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 2000)
    } catch {
      setCopyError('Could not copy automatically. Copy the URL from the address bar.')
    }
  }

  const openQr = () => {
    dialogRef.current?.showModal()
  }

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          onClick={handleCopy}
          className="inline-flex cursor-pointer items-center gap-1.5 rounded-[4px] border border-line bg-surface px-3 py-1.5 text-sm font-medium text-ink transition-colors hover:border-ink/40"
        >
          {copied ? <CheckIcon className="h-4 w-4 text-success" /> : <CopyIcon className="h-4 w-4 text-muted" />}
          <span>{copied ? 'Link copied' : 'Copy link'}</span>
        </button>

        <button
          type="button"
          onClick={openQr}
          className="inline-flex cursor-pointer items-center gap-1.5 rounded-[4px] border border-line bg-surface px-3 py-1.5 text-sm font-medium text-ink transition-colors hover:border-ink/40"
        >
          <QrIcon className="h-4 w-4 text-muted" />
          <span>QR code</span>
        </button>
      </div>

      {copyError && <p className="text-xs text-accent">{copyError}</p>}

      <dialog
        ref={dialogRef}
        aria-labelledby={titleId}
        {...({ closedby: 'any' })}
        className="m-auto w-[min(92vw,340px)] rounded-[6px] border border-line bg-surface p-6 text-ink"
      >
        <div className="space-y-4">
          <div className="flex items-start justify-between gap-4">
            <div>
              <h1 id={titleId} className="font-serif text-xl font-medium leading-snug text-ink">
                Share poll
              </h1>
              <p className="mt-1 text-sm text-muted">{title}</p>
            </div>
          </div>

          <div className="flex justify-center rounded-[4px] border border-line bg-paper p-5">
            <QRCodeSVG value={pollUrl} size={184} bgColor="#faf8f4" fgColor="#1c1b18" />
          </div>

          <p className="break-all font-mono text-xs text-muted">{pollUrl}</p>

          <form method="dialog" className="flex justify-end">
            <button
              type="submit"
              autoFocus
              className="cursor-pointer rounded-[4px] border border-line bg-surface px-3.5 py-1.5 text-sm font-medium text-ink hover:border-ink/40"
            >
              Close
            </button>
          </form>
        </div>
      </dialog>
    </div>
  )
}
