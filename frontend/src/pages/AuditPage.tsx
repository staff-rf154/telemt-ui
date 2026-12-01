import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Button, Card, TextInput } from '@gravity-ui/uikit';
import { api, downloadFile } from '../api/client';
import type { AuditEvent, AuditResponse } from '../api/types';
import { PageHeader } from '../components/PageHeader';
import { DataTable, type Column } from '../components/DataTable';
import { EmptyBlock, ErrorBlock, LoadingBlock } from '../components/States';
import { useDebounced } from '../lib/hooks';
import { formatDateTime } from '../lib/format';
import { notifyError } from '../lib/toaster';

const PAGE_SIZE = 50;

export function AuditPage() {
  const [action, setAction] = useState('');
  const [actor, setActor] = useState('');
  const [target, setTarget] = useState('');
  const [from, setFrom] = useState('');
  const [to, setTo] = useState('');
  const [page, setPage] = useState(1);
  const debouncedAction = useDebounced(action, 300);
  const debouncedActor = useDebounced(actor, 300);
  const debouncedTarget = useDebounced(target, 300);

  const params = new URLSearchParams();
  if (debouncedAction) params.set('action', debouncedAction);
  if (debouncedActor) params.set('actor', debouncedActor);
  if (debouncedTarget) params.set('target', debouncedTarget);
  if (from) params.set('from', new Date(`${from}T00:00:00`).toISOString());
  if (to) params.set('to', new Date(`${to}T23:59:59`).toISOString());
  params.set('page', String(page));
  params.set('page_size', String(PAGE_SIZE));

  const auditQuery = useQuery({
    queryKey: ['audit', params.toString()],
    queryFn: () => api.get<AuditResponse>(`/api/audit?${params.toString()}`),
  });

  const events = auditQuery.data?.events ?? [];
  const total = auditQuery.data?.total ?? 0;
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));

  const columns: Column<AuditEvent>[] = [
    { key: 'ts', title: 'Время', render: (row) => formatDateTime(row.TS) },
    { key: 'action', title: 'Действие', render: (row) => <span className="mono">{row.Action}</span> },
    { key: 'actor', title: 'Автор', render: (row) => row.ActorUsername || '—' },
    { key: 'ip', title: 'IP', hideOnMobile: true, render: (row) => <span className="mono">{row.ActorIP || '—'}</span> },
    { key: 'country', title: 'Страна', hideOnMobile: true, render: (row) => row.ActorCountry || '—' },
    { key: 'target', title: 'Объект', hideOnMobile: true, render: (row) => row.Target || '—' },
    { key: 'details', title: 'Детали', render: (row) => <span className="details-cell">{row.Details || '—'}</span> },
  ];

  const resetFilters = () => {
    setAction('');
    setActor('');
    setTarget('');
    setFrom('');
    setTo('');
    setPage(1);
  };

  return (
    <div className="page">
      <PageHeader
        title="Журнал аудита"
        description="Все значимые действия администраторов и системы."
        crumbs={[{ label: 'Главная' }, { label: 'Аудит' }]}
        actions={
          <Button
            view="outlined"
            onClick={() => {
              void downloadFile('/api/audit/export.csv').catch((err) => notifyError(err instanceof Error ? err.message : 'Ошибка экспорта'));
            }}
          >
            Экспорт CSV
          </Button>
        }
      />

      <Card view="filled" padding="l" className="panel">
        <div className="filters filters_wrap">
          <TextInput value={action} onUpdate={(v) => { setAction(v); setPage(1); }} placeholder="Действие, например client.created" hasClear />
          <TextInput value={actor} onUpdate={(v) => { setActor(v); setPage(1); }} placeholder="Автор" hasClear />
          <TextInput value={target} onUpdate={(v) => { setTarget(v); setPage(1); }} placeholder="Объект" hasClear />
          <label className="filter-date">
            <span>С</span>
            <input type="date" className="native-input" value={from} onChange={(e) => { setFrom(e.target.value); setPage(1); }} />
          </label>
          <label className="filter-date">
            <span>По</span>
            <input type="date" className="native-input" value={to} onChange={(e) => { setTo(e.target.value); setPage(1); }} />
          </label>
          <Button view="flat" onClick={resetFilters}>
            Сбросить
          </Button>
        </div>
      </Card>

      {auditQuery.isLoading && <LoadingBlock text="Загрузка журнала…" />}
      {auditQuery.isError && <ErrorBlock error={auditQuery.error} onRetry={() => void auditQuery.refetch()} />}
      {auditQuery.data && (
        <>
          <DataTable
            columns={columns}
            rows={events}
            rowKey={(row) => String(row.ID)}
            caption="События аудита"
            empty={<EmptyBlock title="Событий нет" description="Попробуйте изменить фильтры или период." />}
          />
          <div className="pagination">
            <Button view="outlined" size="s" disabled={page <= 1} onClick={() => setPage((p) => Math.max(1, p - 1))}>
              Назад
            </Button>
            <span>
              Страница {page} из {totalPages} · всего {total}
            </span>
            <Button view="outlined" size="s" disabled={page >= totalPages} onClick={() => setPage((p) => p + 1)}>
              Вперёд
            </Button>
          </div>
        </>
      )}
    </div>
  );
}
