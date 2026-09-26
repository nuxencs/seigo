import { X } from "lucide-react";
import { useEffect, useId, useRef, type ReactNode } from "react";
import { IconButton } from "./Button";

type DetailDialogProps = {
  children: ReactNode;
  onClose: () => void;
  open: boolean;
  title: string;
  wide?: boolean;
};

export function DetailDialog({ children, onClose, open, title, wide = false }: DetailDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const titleID = useId();

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (open && !dialog.open) dialog.showModal();
    if (!open && dialog.open) dialog.close();
  }, [open]);

  return (
    <dialog
      aria-labelledby={titleID}
      className={`detail-dialog${wide ? " detail-dialog--wide" : ""}`}
      onClick={(event) => { if (event.target === event.currentTarget) event.currentTarget.close(); }}
      onClose={onClose}
      ref={dialogRef}
    >
      <div className="detail-dialog__surface">
        <header className="detail-dialog__header">
          <h2 id={titleID}>{title}</h2>
          <IconButton autoFocus label="Close details" onClick={() => dialogRef.current?.close()}><X aria-hidden="true" /></IconButton>
        </header>
        <div className="detail-dialog__body">{children}</div>
      </div>
    </dialog>
  );
}
