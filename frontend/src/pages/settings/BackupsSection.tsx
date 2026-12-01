import { useEffect, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Alert, Button, Card, Label, Switch, TextInput } from '@gravity-ui/uikit';
import { api, ApiError } from '../../api/client';
import type { BackupsResponse } from '../../api/types';
import { useAuth } from '../../auth/AuthContext';
import { Field } from '../../components/Field';
import { ConfirmDialog } from '../../components/ConfirmDialog';
import { LoadingBlock, ErrorBlock } from '../../components/States';
import { formatDateTime, formatSeconds } from '../../lib/format';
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
  const [enabled, setEnabled] = useState(false);
  const [intervalHours, setIntervalHours] = useState('24');
  const [keep, setKeep] = useState('7');
  const [fields, setFields] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);
  const [runOpen, setRunOpen] = useState(false);
  const [running, setRunning] = useState(false);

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

  const data = backupsQuery.data;

  return (
    <Card view="filled" padding="l" className="panel">
      <div className="panel__head">
        <h2 className="panel__title">Резервные копии</h2>
        {isAdmin && (
          <Button view="outlined" onClick={() => setRunOpen(true)}>
            Создать копию сейчас
          </Button>
        )}
      </div>

      {backupsQuery.isLoading && <LoadingBlock text="Загрузка расписания…" />}
      {backupsQuery.isError && <ErrorBlock error={backupsQuery.error} />}

      {data && (
        <>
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

          <dl className="details details_bordered">
            <div>
              <dt>Последний запуск</dt>
              <dd>{formatDateTime(data.status.LastStartedAt)}</dd>
            </div>
            <div>
              <dt>Завершено</dt>
              <dd>{formatDateTime(data.status.LastFinishedAt)}</dd>
            </div>
            <div>
              <dt>Статус</dt>
              <dd>
                <Label theme={data.status.LastStatus === 'ok' ? 'success' : data.status.LastStatus === 'error' ? 'danger' : 'info'} size="s">
                  {data.status.LastStatus || 'не выполнялось'}
                </Label>
              </dd>
            </div>
            <div>
              <dt>Файл</dt>
              <dd className="mono">{data.status.LastPath || '—'}</dd>
            </div>
            <div>
              <dt>Следующий запуск</dt>
              <dd>{formatDateTime(data.status.NextRunAt)}</dd>
            </div>
            <div>
              <dt>Интервал</dt>
              <dd>{formatSeconds(data.schedule.IntervalSecs)}</dd>
            </div>
          </dl>
          {data.status.LastError && <Alert theme="danger" title="Ошибка" message={data.status.LastError} />}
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
