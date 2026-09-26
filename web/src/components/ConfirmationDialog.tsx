import { AlertTriangle } from "lucide-react";
import { useEffect, useId, useRef } from "react";
import { Button } from "./Button";
import { InlineMessage } from "./InlineMessage";
import { StatefulButton } from "./StatefulButton";
import { WorkingIcon } from "./WorkingIcon";

type ConfirmationDialogProps = {
  busy?: boolean;
  confirmLabel: string;
  description: string;
  error?: string;
  onClose: () => void;
  onConfirm: () => void;
  open: boolean;
  pendingLabel?: string;
  title: string;
};

export function ConfirmationDialog({
  busy = false,
  confirmLabel,
  description,
  error = "",
  onClose,
  onConfirm,
  open,
  pendingLabel = "Working...",
  title,
}: ConfirmationDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const cancelRef = useRef<HTMLButtonElement>(null);
  const titleID = useId();
  const descriptionID = useId();

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (open && !dialog.open) {
      dialog.showModal();
      cancelRef.current?.focus();
    }
    if (!open && dialog.open) dialog.close();
  }, [open]);

  function close() {
    if (!busy) dialogRef.current?.close();
  }

  return (
    <dialog
      aria-describedby={descriptionID}
      aria-labelledby={titleID}
      className="detail-dialog confirm-dialog"
      onCancel={(event) => { if (busy) event.preventDefault(); }}
      onClick={(event) => { if (event.target === event.currentTarget) close(); }}
      onClose={onClose}
      ref={dialogRef}
    >
      <div className="detail-dialog__surface">
        <div className="confirm-dialog__body">
          <span className="confirm-dialog__icon"><AlertTriangle aria-hidden="true" /></span>
          <div>
            <h2 id={titleID}>{title}</h2>
            <p id={descriptionID}>{description}</p>
          </div>
        </div>
        {error && <InlineMessage className="confirm-dialog__error">{error}</InlineMessage>}
        <div className="confirm-dialog__actions">
          <Button disabled={busy} onClick={close} ref={cancelRef}>Cancel</Button>
          <StatefulButton active={busy} activeContent={<><WorkingIcon active /> {pendingLabel}</>} disabled={busy} idleContent={confirmLabel} onClick={onConfirm} variant="danger" />
        </div>
      </div>
    </dialog>
  );
}
