import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Alert, Button, Card, TextInput } from '@gravity-ui/uikit';
import { api, ApiError } from '../api/client';
import type { RiskEvent, RiskThreshold } from '../api/types';
import { useAuth } from '../auth/AuthContext';
import { PageHeader } from '../components/PageHeader';
import { DataTable, type Column } from '../components/DataTable';
import { SeverityBadge } from '../components/Badges';
import { EmptyBlock, ErrorBlock, LoadingBlock } from '../components/States';
import { countryFlag, formatDateTime } from '../lib/format';
import { notifySuccess } from '../lib/toaster';

const thresholdLabels: Record<string, { label: string; hint: string; unit: string }> = {
  unique_ips_24h: { label: 'Уникальных IP за 24 часа', hint: 'Сколько разных IP допускается у клиента за сутки', unit: 'IP' },
  connections_1h: { label: 'Соединений за час', hint: 'Порог числа соединений за час', unit: 'соед.' },
  traffic_24h_mb: { label: 'Трафик за 24 часа', hint: 'Порог суммарного трафика за сутки', unit: 'МБ' },
};

export function RiskPage() {
  const { isAdmin } = useAuth();
  const queryClient = useQueryClient();
  const [page, setPage] = useState(1);

  const eventsQuery = useQuery({
    queryKey: ['risk-events', page],
    queryFn: () => api.get<{ events: RiskEvent[] | null; page: number; page_size: number }>(`/api/risk/events?page=${page}&page_size=100`),
  });
  const thresholdsQuery = useQuery({
    queryKey: ['risk-thresholds'],
    queryFn: () => api.get<{ thresholds: RiskThreshold[] | null }>('/api/risk/thresholds'),
  });

  const events = eventsQuery.data?.events ?? [];
  const thresholds = thresholdsQuery.data?.thresholds ?? [];
  const totalPages = Math.max(1, page + (events.length === 100 ? 1 : 0));

  const columns: Column<RiskEvent>[] = [
    { key: 'ts', title: 'Время', render: (row) => formatDateTime(row.ts) },
    { key: 'severity', title: 'Уровень', render: (row) => <SeverityBadge severity={row.severity} /> },
    {
      key: 'client',
      title: 'Клиент',
      render: (row) => (
        <Link to={`/clients/${row.client_id}`} className="table-link">
          {row.client_id.slice(0, 8)}
        </Link>
      ),
    },
    { key: 'reason', title: 'Причина', render: (row) => row.reason },
    { key: 'country', title: 'Страна', hideOnMobile: true, render: (row) => (row.country_code ? `${countryFlag(row.country_code)} ${row.country_code}` : '—') },
    { key: 'ip', title: 'IP', hideOnMobile: true, render: (row) => (row.ip ? <span className="mono">{row.ip}</span> : '—') },
    { key: 'details', title: 'Детали', render: (row) => <span className="details-cell">{row.details || '—'}</span> },
  ];

  return (
    <div className="page">
      <PageHeader
        title="Риски"
        description="Подозрительная активность клиентов и пороги срабатывания."
        crumbs={[{ label: 'Главная' }, { label: 'Риски' }]}
      />

      <Card view="filled" padding="l" className="panel">
        <h2 className="panel__title">Пороги</h2>
        {thresholdsQuery.isLoading && <LoadingBlock text="Загрузка порогов…" />}
        {thresholdsQuery.isError && <ErrorBlock error={thresholdsQuery.error} />}
        {thresholds.length > 0 && (
          <ThresholdsForm
            key={thresholds.map((t) => `${t.ID}:${t.Value}`).join(',')}
            thresholds={thresholds}
            readOnly={!isAdmin}
            onSaved={() => {
              void queryClient.invalidateQueries({ queryKey: ['risk-thresholds'] });
            }}
          />
        )}
      </Card>

      <Card view="filled" padding="l" className="panel">
        <h2 className="panel__title">События</h2>
        {eventsQuery.isLoading && <LoadingBlock text="Загрузка событий…" />}
        {eventsQuery.isError && <ErrorBlock error={eventsQuery.error} onRetry={() => void eventsQuery.refetch()} />}
        {eventsQuery.data && (
          <>
            <DataTable
              columns={columns}
              rows={events}
              rowKey={(row) => String(row.id)}
              caption="События риска"
              empty={<EmptyBlock title="Событий нет" description="Подозрительной активности не зафиксировано." />}
            />
            <div className="pagination">
              <Button view="outlined" size="s" disabled={page <= 1} onClick={() => setPage((p) => Math.max(1, p - 1))}>
                Назад
              </Button>
              <span>Страница {page}</span>
              <Button view="outlined" size="s" disabled={events.length < 100} onClick={() => setPage((p) => p + 1)}>
                Вперёд
              </Button>
            </div>
            {totalPages > 1 && <p className="hint">Показаны последние события постранично.</p>}
          </>
        )}
      </Card>
    </div>
  );
}

function ThresholdsForm({ thresholds, readOnly, onSaved }: { thresholds: RiskThreshold[]; readOnly: boolean; onSaved: () => void }) {
  const [values, setValues] = useState<Record<string, string>>(() => Object.fromEntries(thresholds.map((t) => [t.ID, String(t.Value)])));
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [fields, setFields] = useState<Record<string, string>>({});

  useEffect(() => {
    setValues(Object.fromEntries(thresholds.map((t) => [t.ID, String(t.Value)])));
  }, [thresholds]);

  const save = async () => {
    setError(null);
    setFields({});
    const payload: Record<string, number> = {};
    const nextFields: Record<string, string> = {};
    for (const [id, raw] of Object.entries(values)) {
      const value = Number(raw);
      if (!Number.isFinite(value) || value < 0) {
        nextFields[id] = 'Введите неотрицательное число';
        continue;
      }
      payload[id] = value;
    }
    if (Object.keys(nextFields).length > 0) {
      setFields(nextFields);
      return;
    }
    setSaving(true);
    try {
      await api.put('/api/risk/thresholds', { thresholds: payload });
      notifySuccess('Пороги сохранены');
      onSaved();
    } catch (err) {
      if (err instanceof ApiError) {
        setFields(err.fields ?? {});
        setError(err.message);
      } else {
        setError('Не удалось сохранить пороги');
      }
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="form">
      <div className="grid-3">
        {thresholds.map((threshold) => {
          const meta = thresholdLabels[threshold.ID] ?? { label: threshold.Name || threshold.ID, hint: '', unit: '' };
          return (
            <div className="field" key={threshold.ID}>
              <label className="field__label" htmlFor={`threshold-${threshold.ID}`}>
                {meta.label}
              </label>
              <TextInput
                id={`threshold-${threshold.ID}`}
                value={values[threshold.ID] ?? ''}
                onUpdate={(value) => setValues({ ...values, [threshold.ID]: value })}
                disabled={readOnly}
                errorMessage={fields[threshold.ID]}
              />
              <div className="field__hint">
                {meta.hint}
                {meta.unit ? ` · ${meta.unit}` : ''}
              </div>
            </div>
          );
        })}
      </div>
      {error && <Alert theme="danger" message={error} />}
      {!readOnly && (
        <div className="form__actions">
          <Button view="action" loading={saving} onClick={() => void save()}>
            Сохранить пороги
          </Button>
        </div>
      )}
    </div>
  );
}
