import type { ReactNode } from 'react';
import { Alert, Button, Loader } from '@gravity-ui/uikit';

export function LoadingBlock({ text = 'Загрузка…' }: { text?: string }) {
  return (
    <div className="state-block" role="status" aria-live="polite">
      <Loader size="m" />
      <span>{text}</span>
    </div>
  );
}

export function ErrorBlock({ title = 'Не удалось загрузить данные', error, onRetry }: { title?: string; error?: unknown; onRetry?: () => void }) {
  const message = error instanceof Error ? error.message : typeof error === 'string' ? error : 'Повторите попытку позже.';
  return (
    <Alert
      theme="danger"
      title={title}
      message={message}
      actions={
        onRetry ? (
          <Button view="outlined" size="s" onClick={onRetry}>
            Повторить
          </Button>
        ) : undefined
      }
    />
  );
}

export function EmptyBlock({ title, description, action }: { title: string; description?: ReactNode; action?: ReactNode }) {
  return (
    <div className="empty-block">
      <div className="empty-block__title">{title}</div>
      {description && <div className="empty-block__description">{description}</div>}
      {action && <div className="empty-block__action">{action}</div>}
    </div>
  );
}
