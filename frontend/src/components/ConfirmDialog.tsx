import type { ReactNode } from 'react';
import { Button, Dialog } from '@gravity-ui/uikit';

type Props = {
  open: boolean;
  title: string;
  description?: ReactNode;
  confirmLabel?: string;
  cancelLabel?: string;
  danger?: boolean;
  loading?: boolean;
  onConfirm: () => void;
  onClose: () => void;
  children?: ReactNode;
};

export function ConfirmDialog({
  open,
  title,
  description,
  confirmLabel = 'Подтвердить',
  cancelLabel = 'Отмена',
  danger,
  loading,
  onConfirm,
  onClose,
  children,
}: Props) {
  return (
    <Dialog open={open} onOpenChange={(value) => !value && onClose()} maxWidth="s">
      <Dialog.Header caption={title} />
      <Dialog.Body>
        <div className="confirm-dialog__text">{description}</div>
        {children}
      </Dialog.Body>
      <Dialog.Footer
        onClickButtonCancel={onClose}
        onClickButtonApply={onConfirm}
        textButtonCancel={cancelLabel}
        textButtonApply={confirmLabel}
        propsButtonApply={{ view: danger ? 'action' : 'action', loading }}
        preset={danger ? 'danger' : 'default'}
      />
    </Dialog>
  );
}

export function ActionButton({ children, onClick, disabled }: { children: ReactNode; onClick: () => void; disabled?: boolean }) {
  return (
    <Button view="flat" size="s" onClick={onClick} disabled={disabled}>
      {children}
    </Button>
  );
}
