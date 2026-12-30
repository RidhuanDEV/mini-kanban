import { useEffect, useId, useRef, type ReactNode } from "react";
import { Button } from "./button";
import { Message } from "./feedback";
import { CloseIcon } from "./icons";

interface DialogProps {
  title: string;
  subtitle?: string | undefined;
  size?: "md" | "lg";
  onClose: () => void;
  children: ReactNode;
}

/**
 * Render it to open it and remove it to close it. The browser traps focus,
 * handles Escape and returns focus to the opener.
 */
export function Dialog({
  title,
  subtitle,
  size = "md",
  onClose,
  children,
}: DialogProps) {
  const ref = useRef<HTMLDialogElement>(null);
  const titleId = useId();

  useEffect(() => {
    const dialog = ref.current;
    dialog?.showModal();
    return () => {
      dialog?.close();
    };
  }, []);

  return (
    <dialog
      ref={ref}
      className={size === "lg" ? "dialog dialog-lg" : "dialog"}
      aria-labelledby={titleId}
      onCancel={(event) => {
        event.preventDefault();
        onClose();
      }}
    >
      <div className="dialog-body">
        <div className="dialog-header">
          <div className="dialog-title-group">
            <h2 id={titleId}>{title}</h2>
            {subtitle !== undefined && subtitle.length > 0 && (
              <p className="quiet mono">{subtitle}</p>
            )}
          </div>
          <Button
            variant="icon"
            size="sm"
            aria-label="Tutup dialog"
            onClick={onClose}
          >
            <CloseIcon size={15} />
          </Button>
        </div>
        <div className="stack">{children}</div>
      </div>
    </dialog>
  );
}

interface ConfirmDialogProps {
  title: string;
  action: string;
  pending: boolean;
  error: string | undefined;
  onConfirm: () => void;
  onClose: () => void;
  children: ReactNode;
}

export function ConfirmDialog({
  title,
  action,
  pending,
  error,
  onConfirm,
  onClose,
  children,
}: ConfirmDialogProps) {
  return (
    <Dialog title={title} onClose={onClose}>
      <p>{children}</p>
      {error !== undefined && <Message tone="danger">{error}</Message>}
      <div className="actions">
        <Button variant="quiet" onClick={onClose}>
          Cancel
        </Button>
        <Button variant="danger" disabled={pending} onClick={onConfirm}>
          {action}
        </Button>
      </div>
    </Dialog>
  );
}
