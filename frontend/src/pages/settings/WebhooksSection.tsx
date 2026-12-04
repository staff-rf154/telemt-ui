import { useEffect, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Alert, Button, Card, Checkbox, Dialog, Label, Switch, TextInput } from '@gravity-ui/uikit';
import { api, ApiError, errorMessage } from '../../api/client';
import type { WebhookEndpoint, WebhookLog } from '../../api/types';
import { useAuth } from '../../auth/AuthContext';
import { Field } from '../../components/Field';
import { DataTable, type Column } from '../../components/DataTable';
import { EmptyBlock, ErrorBlock, LoadingBlock } from '../../components/States';
import { ConfirmDialog } from '../../components/ConfirmDialog';
import { formatDateTime } from '../../lib/format';
import { notifyError, notifySuccess } from '../../lib/toaster';

const webhookEvents = [
  'client.created',
  'client.updated',
  'client.deleted',
  'client.secret_rotated',
  'telemt.config.updated',
  'test',
  '*',
];

const webhookSample = {
  event: 'test',
  ts: new Date().toISOString(),
  data: { message: 'Проверка вебхука telemt-ui' },
};

const webhookSampleJSON = JSON.stringify(webhookSample, null, 2);

export function WebhooksSection() {
  const { isAdmin } = useAuth();
  const queryClient = useQueryClient();
  const [dialog, setDialog] = useState<{ mode: 'create' } | { mode: 'edit'; endpoint: WebhookEndpoint } | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<WebhookEndpoint | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [createdSecret, setCreatedSecret] = useState<string | null>(null);
  const [sendingSample, setSendingSample] = useState(false);

  const webhooksQuery = useQuery({
    queryKey: ['webhooks'],
    queryFn: () => api.get<{ endpoints: WebhookEndpoint[] | null }>('/api/webhooks'),
    enabled: isAdmin,
  });
  const logQuery = useQuery({
    queryKey: ['webhook-log'],
    queryFn: () => api.get<{ log: WebhookLog[] | null }>('/api/webhooks/log?page=1&page_size=100'),
    enabled: isAdmin,
  });

  const invalidate = async () => {
    await queryClient.invalidateQueries({ queryKey: ['webhooks'] });
    await queryClient.invalidateQueries({ queryKey: ['webhook-log'] });
  };

  const toggle = async (endpoint: WebhookEndpoint, enabled: boolean) => {
    try {
      await api.put(`/api/webhooks/${endpoint.id}`, { enabled });
      await invalidate();
    } catch (err) {
      notifyError(errorMessage(err));
    }
  };

  const test = async (endpoint: WebhookEndpoint) => {
    try {
      await api.post(`/api/webhooks/${endpoint.id}/test`);
      notifySuccess('Тестовое событие отправлено');
      await invalidate();
    } catch (err) {
      notifyError(errorMessage(err));
    }
  };

  const remove = async () => {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await api.del(`/api/webhooks/${deleteTarget.id}`);
      notifySuccess('Вебхук удалён');
      setDeleteTarget(null);
      await invalidate();
    } catch (err) {
      notifyError(errorMessage(err));
    } finally {
      setDeleting(false);
    }
  };

  if (!isAdmin) {
    return (
      <Card view="filled" padding="l" className="panel">
        <EmptyBlock title="Доступ ограничен" description="Управление вебхуками доступно администраторам." />
      </Card>
    );
  }

  const endpoints = webhooksQuery.data?.endpoints ?? [];

  const sendSampleToAll = async () => {
    if (endpoints.length === 0) return;
    setSendingSample(true);
    try {
      const results = await Promise.allSettled(
        endpoints.map((endpoint) => api.post(`/api/webhooks/${endpoint.id}/test`)),
      );
      const ok = results.filter((result) => result.status === 'fulfilled').length;
      const failed = results.length - ok;
      if (failed === 0) {
        notifySuccess(`Пример отправлен: ${ok} из ${results.length}`);
      } else {
        const details = results
          .map((result, index) =>
            result.status === 'rejected'
              ? `${endpoints[index].url}: ${errorMessage(result.reason)}`
              : null,
          )
          .filter((line): line is string => line !== null)
          .join('\n');
        notifyError(`Отправлено ${ok} из ${results.length}, ошибок: ${failed}\n${details}`);
      }
      await invalidate();
    } catch (err) {
      notifyError(err instanceof Error ? err.message : 'Не удалось отправить пример');
    } finally {
      setSendingSample(false);
    }
  };

  const columns: Column<WebhookEndpoint>[] = [
    { key: 'url', title: 'URL', render: (row) => <span className="mono break-all">{row.url}</span> },
    {
      key: 'enabled',
      title: 'Статус',
      render: (row) => (
        <Switch checked={row.enabled} onUpdate={(value) => void toggle(row, value)} />
      ),
    },
    { key: 'events', title: 'События', render: (row) => (row.events.length > 0 ? row.events.join(', ') : 'все') },
    { key: 'secret', title: 'Секрет', render: (row) => (row.secret_set ? <Label theme="success" size="s">задан</Label> : <Label theme="warning" size="s">нет</Label>) },
    { key: 'updated', title: 'Изменён', hideOnMobile: true, render: (row) => formatDateTime(row.updated_at) },
    {
      key: 'actions',
      title: '',
      align: 'right',
      render: (row) => (
        <div className="row-actions">
          <Button view="flat" size="s" onClick={() => void test(row)}>
            Тест
          </Button>
          <Button view="flat" size="s" onClick={() => setDialog({ mode: 'edit', endpoint: row })}>
            Изменить
          </Button>
          <Button view="flat" size="s" onClick={() => setDeleteTarget(row)}>
            Удалить
          </Button>
        </div>
      ),
    },
  ];

  const logColumns: Column<WebhookLog>[] = [
    { key: 'ts', title: 'Время', render: (row) => formatDateTime(row.TS) },
    { key: 'url', title: 'URL', render: (row) => <span className="mono break-all">{row.URL}</span> },
    { key: 'status', title: 'Статус', render: (row) => <Label theme={row.Status === 'ok' ? 'success' : 'danger'} size="s">{row.Status}</Label> },
    { key: 'http', title: 'HTTP', render: (row) => row.HTTPStatus || '—' },
    { key: 'duration', title: 'Длительность', hideOnMobile: true, render: (row) => `${row.DurationMS} мс` },
    { key: 'error', title: 'Ошибка', render: (row) => row.Error || '—' },
  ];

  return (
    <div className="stack">
      <Card view="filled" padding="l" className="panel">
        <div className="panel__head">
          <h2 className="panel__title">Вебхуки</h2>
          <Button view="action" onClick={() => setDialog({ mode: 'create' })}>
            Добавить вебхук
          </Button>
        </div>
        {createdSecret && (
          <Alert
            theme="info"
            title="Секрет вебхука"
            message={`Сохраните секрет: ${createdSecret}. Он показывается один раз.`}
            onClose={() => setCreatedSecret(null)}
          />
        )}
        {webhooksQuery.isLoading && <LoadingBlock text="Загрузка вебхуков…" />}
        {webhooksQuery.isError && <ErrorBlock error={webhooksQuery.error} onRetry={() => void webhooksQuery.refetch()} />}
        {webhooksQuery.data && (
          <DataTable
            columns={columns}
            rows={endpoints}
            rowKey={(row) => row.id}
            caption="Вебхуки"
            empty={<EmptyBlock title="Вебхуков нет" description="Добавьте endpoint, чтобы получать уведомления о событиях." />}
          />
        )}
      </Card>

      <Card view="filled" padding="l" className="panel">
        <div className="panel__head">
          <h2 className="panel__title">Пример события</h2>
          <Button
            view="normal"
            onClick={() => void sendSampleToAll()}
            loading={sendingSample}
            disabled={endpoints.length === 0}
          >
            Отправить пример всем
          </Button>
        </div>
        <p className="hint">
          Тело POST-запроса, которое получают endpoint'ы. Запрос подписывается заголовком
          <span className="mono"> X-Telemt-Ui-Signature</span> (HMAC-SHA256 с секретом вебхука).
        </p>
        <pre className="code-block">{webhookSampleJSON}</pre>
        <p className="hint">
          Кнопка отправляет пример на все настроенные endpoint'ы, включая выключенные.
        </p>
      </Card>

      <Card view="filled" padding="l" className="panel">
        <h2 className="panel__title">Журнал доставки</h2>
        {logQuery.isLoading && <LoadingBlock text="Загрузка журнала…" />}
        {logQuery.isError && <ErrorBlock error={logQuery.error} />}
        {logQuery.data && (
          <DataTable
            columns={logColumns}
            rows={logQuery.data.log ?? []}
            rowKey={(row) => String(row.ID)}
            caption="Журнал вебхуков"
            empty={<EmptyBlock title="Доставок пока не было" />}
          />
        )}
      </Card>

      {dialog && (
        <WebhookDialog
          key={dialog.mode === 'edit' ? dialog.endpoint.id : 'create'}
          endpoint={dialog.mode === 'edit' ? dialog.endpoint : undefined}
          onClose={() => setDialog(null)}
          onSaved={(secret) => {
            setDialog(null);
            if (secret) setCreatedSecret(secret);
            void invalidate();
          }}
        />
      )}

      <ConfirmDialog
        open={deleteTarget !== null}
        title="Удалить вебхук?"
        description={`Endpoint ${deleteTarget?.url ?? ''} перестанет получать события.`}
        danger
        loading={deleting}
        confirmLabel="Удалить"
        onClose={() => setDeleteTarget(null)}
        onConfirm={() => void remove()}
      />
    </div>
  );
}

function WebhookDialog({
  endpoint,
  onClose,
  onSaved,
}: {
  endpoint?: WebhookEndpoint;
  onClose: () => void;
  onSaved: (secret?: string) => void;
}) {
  const [url, setUrl] = useState(endpoint?.url ?? '');
  const [secret, setSecret] = useState('');
  const [enabled, setEnabled] = useState(endpoint?.enabled ?? true);
  const [events, setEvents] = useState<string[]>(endpoint?.events ?? []);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const toggleEvent = (event: string) => {
    setEvents((prev) => (prev.includes(event) ? prev.filter((item) => item !== event) : [...prev, event]));
  };

  const save = async () => {
    setSaving(true);
    setError(null);
    setFields({});
    try {
      if (endpoint) {
        await api.put(`/api/webhooks/${endpoint.id}`, { url, secret: secret || undefined, enabled, events });
        notifySuccess('Вебхук обновлён');
        onSaved();
      } else {
        const result = await api.post<{ endpoint: WebhookEndpoint; secret: string }>('/api/webhooks', { url, secret, enabled, events });
        notifySuccess('Вебхук создан');
        onSaved(result.secret);
      }
    } catch (err) {
      if (err instanceof ApiError) {
        setFields(err.fields ?? {});
        setError(err.message);
      } else {
        setError('Не удалось сохранить вебхук');
      }
    } finally {
      setSaving(false);
    }
  };

  useEffect(() => {
    if (endpoint) {
      setUrl(endpoint.url);
      setEnabled(endpoint.enabled);
      setEvents(endpoint.events);
    }
  }, [endpoint]);

  return (
    <Dialog open onOpenChange={(value) => !value && onClose()} maxWidth="m">
      <Dialog.Header caption={endpoint ? 'Изменить вебхук' : 'Новый вебхук'} />
      <Dialog.Body>
        <div className="form">
          <Field label="URL" error={fields.url} hint="HTTPS-адрес, принимающий POST-запросы">
            <TextInput value={url} onUpdate={setUrl} placeholder="https://example.com/hooks/telemt" />
          </Field>
          <Field label="Секрет" error={fields.secret} hint={endpoint?.secret_set ? 'Оставьте пустым, чтобы не менять' : 'Необязательно: будет сгенерирован'}>
            <TextInput value={secret} onUpdate={setSecret} type="password" />
          </Field>
          <div className="switch-row">
            <Switch checked={enabled} onUpdate={setEnabled} content="Вебхук включён" />
          </div>
          <div className="field">
            <div className="field__label">События</div>
            <div className="checkbox-grid">
              {webhookEvents.map((event) => (
                <Checkbox key={event} checked={events.includes(event)} onUpdate={() => toggleEvent(event)} content={event} />
              ))}
            </div>
            <div className="field__hint">Если ничего не выбрано, отправляются все события.</div>
          </div>
          {error && <Alert theme="danger" message={error} />}
        </div>
      </Dialog.Body>
      <Dialog.Footer
        onClickButtonCancel={onClose}
        onClickButtonApply={() => void save()}
        textButtonCancel="Отмена"
        textButtonApply={endpoint ? 'Сохранить' : 'Создать'}
        propsButtonApply={{ view: 'action', loading: saving, disabled: !url.trim() }}
      />
    </Dialog>
  );
}
