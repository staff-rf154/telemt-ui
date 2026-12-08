import { useEffect, useRef, useState, type ChangeEvent } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Alert, Button, Card, Label, Switch, TextInput } from '@gravity-ui/uikit';
import { api, ApiError, downloadFile, uploadFile } from '../../api/client';
import type { BackupFile, BackupsResponse } from '../../api/types';
import { useAuth } from '../../auth/AuthContext';
import { Field } from '../../components/Field';
import { ConfirmDialog } from '../../components/ConfirmDialog';
import { DataTable, type Column } from '../../components/DataTable';
import { LoadingBlock, ErrorBlock, EmptyBlock } from '../../components/States';
import { formatBytes, formatDateTime, formatSeconds } from '../../lib/format';
import { notifyError, notifySuccess } from '../../lib/toaster';

export function BackupsSection() {
  return (
    <div className="stack">
      <BackupsCard />
      <QuotaResetCard />
    </div>
  );
}

function BackupsCard() {
  const { isAdmin } = useAuth();
  const queryClient = useQueryClient();
  const fileInputRef = useRef<HTMLInputElement>(null);
  const [enabled, setEnabled] = useState(false);
  const [intervalHours, setIntervalHours] = useState('24');
  const [keep, setKeep] = useState('7');
  const [fields, setFields] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);
  const [runOpen, setRunOpen] = useState(false);
  const [running, setRunning] = useState(false);
  const [restoreTarget, setRestoreTarget] = useState<string | null>(null);
  const [pendingUpload, setPendingUpload] = useState<File | null>(null);
  const [restoring, setRestoring] = useState(false);
  const [uploading, setUploading] = useState(false);

  const backupsQuery = useQuery({
    queryKey: ['backups'],
    queryFn: () => api.get<BackupsResponse>('/api/backups'),
    refetchInterval: 30_000,
  });

  useEffect(() => {
    const schedule = backupsQuery.data?.schedule;
    if (!schedule) return;
    setEnabled(schedule.Enabled);
    setIntervalHours(String(Math.max(1, Math.round(schedule.IntervalSecs / 3600))));
    setKeep(String(schedule.Keep));
  }, [backupsQuery.data?.schedule]);

  const save = async () => {
    setSaving(true);
    setFields({});
    try {
      await api.put('/api/backups', {
        enabled,
        interval_secs: Math.round(Number(intervalHours) * 3600),
        keep: Number(keep),
      });
      notifySuccess('Расписание резервных копий сохранено');
      await queryClient.invalidateQueries({ queryKey: ['backups'] });
    } catch (err) {
      if (err instanceof ApiError) {
        setFields(err.fields ?? {});
        notifyError(err.message);
      } else {
        notifyError('Не удалось сохранить расписание');
      }
    } finally {
      setSaving(false);
    }
  };

  const run = async () => {
    setRunning(true);
    try {
      await api.post('/api/backups/run');
      notifySuccess('Резервная копия создана');
      await queryClient.invalidateQueries({ queryKey: ['backups'] });
      setRunOpen(false);
    } catch (err) {
      notifyError(err instanceof Error ? err.message : 'Не удалось создать резервную копию');
    } finally {
      setRunning(false);
    }
  };

  const reloadAfterRestart = () => {
    window.setTimeout(() => window.location.reload(), 6000);
  };

  const download = async (name: string) => {
    try {
      await downloadFile(`/api/backups/download?name=${encodeURIComponent(name)}`);
    } catch (err) {
      notifyError(err instanceof Error ? err.message : 'Не удалось скачать файл');
    }
  };

  const restore = async () => {
    if (!restoreTarget) return;
    setRestoring(true);
    try {
      await api.post('/api/backups/restore', { name: restoreTarget });
      setRestoreTarget(null);
      notifySuccess('Восстановление запущено. Панель перезапустится.');
      reloadAfterRestart();
    } catch (err) {
      notifyError(err instanceof Error ? err.message : 'Не удалось восстановить резервную копию');
    } finally {
      setRestoring(false);
    }
  };

  const upload = async () => {
    if (!pendingUpload) return;
    setUploading(true);
    try {
      await uploadFile('/api/backups/upload', pendingUpload);
      setPendingUpload(null);
      notifySuccess('Файл загружен. Восстановление запущено, панель перезапустится.');
      reloadAfterRestart();
    } catch (err) {
      notifyError(err instanceof Error ? err.message : 'Не удалось загрузить резервную копию');
    } finally {
      setUploading(false);
    }
  };

  const onPickFile = (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (file) setPendingUpload(file);
  };

  const data = backupsQuery.data;
  const files = data?.files ?? [];
  const status = data?.status;
  const lastAt = status?.LastFinishedAt || status?.LastStartedAt;
  const startedDate = status?.LastStartedAt ? new Date(status.LastStartedAt) : null;
  const finishedDate = status?.LastFinishedAt ? new Date(status.LastFinishedAt) : null;
  const durationSecs =
    startedDate && finishedDate && !Number.isNaN(startedDate.getTime()) && !Number.isNaN(finishedDate.getTime())
      ? (finishedDate.getTime() - startedDate.getTime()) / 1000
      : null;
  const statusText = !status?.LastStatus
    ? 'Не выполнялось'
    : status.LastStatus === 'ok'
      ? 'Успешно'
      : status.LastStatus === 'error'
        ? 'Ошибка'
        : status.LastStatus;

  const columns: Column<BackupFile>[] = [
    {
      key: 'name',
      title: 'Файл',
      render: (row) => <span className="mono">{row.name}</span>,
    },
    {
      key: 'size',
      title: 'Размер',
      align: 'right',
      render: (row) => formatBytes(row.size),
    },
    {
      key: 'modified',
      title: 'Изменён',
      hideOnMobile: true,
      render: (row) => formatDateTime(row.modified_at),
    },
    {
      key: 'actions',
      title: '',
      align: 'right',
      render: (row) => (
        <div className="row-actions">
          <Button view="flat" size="s" onClick={() => void download(row.name)}>
            Скачать
          </Button>
          {isAdmin && (
            <Button view="flat" size="s" onClick={() => setRestoreTarget(row.name)}>
              Восстановить
            </Button>
          )}
        </div>
      ),
    },
  ];

  return (
    <Card view="filled" padding="l" className="panel">
      <div className="panel__head">
        <h2 className="panel__title">Резервные копии</h2>
        {isAdmin && (
          <div className="row-actions">
            <Button view="outlined" onClick={() => fileInputRef.current?.click()}>
              Загрузить с ПК
            </Button>
            <Button view="outlined" onClick={() => setRunOpen(true)}>
              Создать копию сейчас
            </Button>
          </div>
        )}
      </div>
      <input
        ref={fileInputRef}
        type="file"
        accept=".db,.sqlite,application/octet-stream"
        style={{ display: 'none' }}
        onChange={onPickFile}
      />

      {backupsQuery.isLoading && <LoadingBlock text="Загрузка расписания…" />}
      {backupsQuery.isError && <ErrorBlock error={backupsQuery.error} />}

      {data && (
        <>
          <dl className="details">
            <div>
              <dt>Последняя копия</dt>
              <dd>
                {formatDateTime(lastAt)}
                {durationSecs !== null && durationSecs >= 1 && (
                  <span className="hint"> · {formatSeconds(durationSecs)}</span>
                )}
              </dd>
            </div>
            <div>
              <dt>Следующий запуск</dt>
              <dd>{formatDateTime(status?.NextRunAt)}</dd>
            </div>
            <div>
              <dt>Статус</dt>
              <dd>
                <Label
                  theme={
                    status?.LastStatus === 'ok' ? 'success' : status?.LastStatus === 'error' ? 'danger' : 'info'
                  }
                  size="s"
                >
                  {statusText}
                </Label>
              </dd>
            </div>
          </dl>
          {status?.LastError && <Alert theme="danger" title="Ошибка" message={status.LastError} />}

          <DataTable
            columns={columns}
            rows={files}
            rowKey={(row) => row.name}
            caption="Файлы резервных копий"
            empty={
              <EmptyBlock
                title="Резервных копий нет"
                description="Выберите файл базы данных на компьютере, чтобы загрузить и восстановить его."
                action={
                  isAdmin ? (
                    <Button view="action" onClick={() => fileInputRef.current?.click()}>
                      Выбрать файл на ПК
                    </Button>
                  ) : undefined
                }
              />
            }
          />

          <div className="form">
            <div className="switch-row">
              <Switch checked={enabled} onUpdate={setEnabled} disabled={!isAdmin} content="Автоматические резервные копии" />
            </div>
            <div className="grid-2">
              <Field label="Интервал, часов" error={fields.interval_secs} hint="Минимум 1 час">
                <TextInput value={intervalHours} onUpdate={setIntervalHours} type="number" disabled={!isAdmin} />
              </Field>
              <Field label="Хранить копий" error={fields.keep} hint="От 1 до 100">
                <TextInput value={keep} onUpdate={setKeep} type="number" disabled={!isAdmin} />
              </Field>
            </div>
            {isAdmin && (
              <div className="form__actions">
                <Button view="action" onClick={() => void save()} loading={saving}>
                  Сохранить расписание
                </Button>
              </div>
            )}
          </div>
        </>
      )}

      <ConfirmDialog
        open={runOpen}
        title="Создать резервную копию?"
        description="Копия базы данных будет сохранена в каталоге резервных копий."
        loading={running}
        confirmLabel="Создать"
        onClose={() => setRunOpen(false)}
        onConfirm={() => void run()}
      />

      <ConfirmDialog
        open={restoreTarget !== null}
        title="Восстановить резервную копию?"
        description={
          <>
            Текущая база данных будет сохранена рядом как <span className="mono">.pre-restore-*</span>, затем панель
            перезапустится. Все изменения после <span className="mono">{restoreTarget}</span> будут потеряны.
          </>
        }
        danger
        loading={restoring}
        confirmLabel="Восстановить"
        onClose={() => setRestoreTarget(null)}
        onConfirm={() => void restore()}
      />

      <ConfirmDialog
        open={pendingUpload !== null}
        title="Загрузить и восстановить?"
        description={
          <>
            Файл <span className="mono">{pendingUpload?.name}</span> будет загружен и использован для восстановления.
            Панель перезапустится, текущая база сохранится как <span className="mono">.pre-restore-*</span>.
          </>
        }
        danger
        loading={uploading}
        confirmLabel="Загрузить и восстановить"
        onClose={() => setPendingUpload(null)}
        onConfirm={() => void upload()}
      />
    </Card>
  );
}

function QuotaResetCard() {
  const { isAdmin } = useAuth();
  const queryClient = useQueryClient();
  const [enabled, setEnabled] = useState(false);
  const [intervalHours, setIntervalHours] = useState('720');
  const [fields, setFields] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);
  const [runOpen, setRunOpen] = useState(false);
  const [running, setRunning] = useState(false);
  const [results, setResults] = useState<Array<{ username: string; ok: boolean; error?: string }> | null>(null);

  const quotaQuery = useQuery({
    queryKey: ['quota-reset'],
    queryFn: () => api.get<{ Enabled: boolean; IntervalSecs: number; UpdatedAt: string }>('/api/quota/reset'),
  });

  useEffect(() => {
    if (!quotaQuery.data) return;
    setEnabled(quotaQuery.data.Enabled);
    setIntervalHours(String(Math.max(1, Math.round(quotaQuery.data.IntervalSecs / 3600))));
  }, [quotaQuery.data]);

  const save = async () => {
    setSaving(true);
    setFields({});
    try {
      await api.put('/api/quota/reset', { enabled, interval_secs: Math.round(Number(intervalHours) * 3600) });
      notifySuccess('Расписание сброса квот сохранено');
      await queryClient.invalidateQueries({ queryKey: ['quota-reset'] });
    } catch (err) {
      if (err instanceof ApiError) {
        setFields(err.fields ?? {});
        notifyError(err.message);
      } else {
        notifyError('Не удалось сохранить расписание');
      }
    } finally {
      setSaving(false);
    }
  };

  const run = async () => {
    setRunning(true);
    try {
      const result = await api.post<{ results: Array<{ username: string; ok: boolean; error?: string }> }>('/api/quota/reset/run');
      setResults(result.results ?? []);
      notifySuccess('Сброс квот выполнен');
      setRunOpen(false);
    } catch (err) {
      notifyError(err instanceof Error ? err.message : 'Не удалось сбросить квоты');
    } finally {
      setRunning(false);
    }
  };

  return (
    <Card view="filled" padding="l" className="panel">
      <div className="panel__head">
        <h2 className="panel__title">Сброс квот</h2>
        {isAdmin && (
          <Button view="outlined" onClick={() => setRunOpen(true)}>
            Сбросить сейчас
          </Button>
        )}
      </div>
      <p className="hint">Периодический сброс использованной квоты трафика у клиентов с ограничением.</p>
      {quotaQuery.isLoading && <LoadingBlock text="Загрузка расписания…" />}
      {quotaQuery.isError && <ErrorBlock error={quotaQuery.error} />}
      {quotaQuery.data && (
        <div className="form">
          <div className="switch-row">
            <Switch checked={enabled} onUpdate={setEnabled} disabled={!isAdmin} content="Автоматический сброс квот" />
          </div>
          <Field label="Интервал, часов" error={fields.interval_secs} hint="Минимум 1 час. 720 часов — 30 дней.">
            <TextInput value={intervalHours} onUpdate={setIntervalHours} type="number" disabled={!isAdmin} />
          </Field>
          {isAdmin && (
            <div className="form__actions">
              <Button view="action" onClick={() => void save()} loading={saving}>
                Сохранить расписание
              </Button>
            </div>
          )}
        </div>
      )}
      {results && (
        <div className="stack">
          <h3 className="panel__subtitle">Результаты последнего сброса</h3>
          {results.length === 0 ? (
            <p className="hint">Нет клиентов с ограничением квоты.</p>
          ) : (
            <ul className="simple-list">
              {results.map((item) => (
                <li key={item.username}>
                  {item.username} — {item.ok ? 'сброшено' : `ошибка: ${item.error}`}
                </li>
              ))}
            </ul>
          )}
        </div>
      )}

      <ConfirmDialog
        open={runOpen}
        title="Сбросить квоты сейчас?"
        description="Использованная квота будет обнулена у всех клиентов с ограничением."
        loading={running}
        confirmLabel="Сбросить"
        onClose={() => setRunOpen(false)}
        onConfirm={() => void run()}
      />
    </Card>
  );
}
