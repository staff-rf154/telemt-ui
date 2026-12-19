import { useMemo, useRef, useState, type ChangeEvent } from 'react';
import { Link } from 'react-router-dom';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Button, Checkbox, Select, TextInput } from '@gravity-ui/uikit';
import { api, downloadFile, uploadFile } from '../api/client';
import type { Client, ClientImportResponse, ClientListResponse } from '../api/types';
import { useAuth } from '../auth/AuthContext';
import { PageHeader } from '../components/PageHeader';
import { KpiTile } from '../components/KpiTile';
import { DataTable, type Column, type SortOrder } from '../components/DataTable';
import { EmptyBlock, ErrorBlock, LoadingBlock } from '../components/States';
import { EnabledBadge } from '../components/Badges';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { CreateClientButton } from '../components/ClientCreateDialog';
import { useDebounced, useSelection } from '../lib/hooks';
import { formatBytes, formatDateTime, formatNumber } from '../lib/format';
import { notifyError, notifySuccess } from '../lib/toaster';

const PAGE_SIZE = 25;

type PendingAction = {
  title: string;
  description: string;
  danger?: boolean;
  run: () => Promise<void>;
};

export function ClientsPage() {
  const { isAdmin } = useAuth();
  const queryClient = useQueryClient();
  const [searchInput, setSearchInput] = useState('');
  const search = useDebounced(searchInput.trim(), 300);
  const [enabledFilter, setEnabledFilter] = useState('all');
  const [sort, setSort] = useState('username');
  const [order, setOrder] = useState<SortOrder>('asc');
  const [page, setPage] = useState(1);
  const { selected, toggle, toggleAll, clear } = useSelection<string>();
  const [pending, setPending] = useState<PendingAction | null>(null);
  const [pendingLoading, setPendingLoading] = useState(false);
  const importInputRef = useRef<HTMLInputElement>(null);
  const [importing, setImporting] = useState(false);

  const params = new URLSearchParams();
  if (search) params.set('search', search);
  if (enabledFilter !== 'all') params.set('enabled', enabledFilter);
  params.set('sort', sort);
  params.set('order', order);
  params.set('page', String(page));
  params.set('page_size', String(PAGE_SIZE));
  const queryKey = ['clients', params.toString()];

  const clientsQuery = useQuery({
    queryKey,
    queryFn: () => api.get<ClientListResponse>(`/api/clients?${params.toString()}`),
  });

  const rows = clientsQuery.data?.clients ?? [];
  const total = clientsQuery.data?.total ?? 0;
  const clientsTotal = clientsQuery.data?.clients_total ?? total;
  const clientsEnabled = clientsQuery.data?.clients_enabled ?? 0;
  const trafficTotal = clientsQuery.data?.traffic_total ?? 0;
  const trafficToday = clientsQuery.data?.traffic_today_total ?? 0;
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  const allSelected = rows.length > 0 && rows.every((row) => selected.has(row.id));

  const invalidate = async () => {
    await queryClient.invalidateQueries({ queryKey: ['clients'] });
  };

  const importClients = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file) return;
    setImporting(true);
    try {
      const result = await uploadFile<ClientImportResponse>('/api/clients/import', file);
      const summary = `Создано: ${result.created}, обновлено: ${result.updated}, ошибок: ${result.failed}`;
      if (result.failed > 0) {
        const errors = result.results
          .filter((item) => item.status === 'failed')
          .slice(0, 3)
          .map((item) => `${item.username || `строка ${item.row}`}: ${item.error ?? 'ошибка'}`)
          .join('; ');
        notifyError(`${summary}. ${errors}`);
      } else {
        notifySuccess(summary);
      }
      await invalidate();
    } catch (err) {
      notifyError(err instanceof Error ? err.message : 'Не удалось импортировать клиентов');
    } finally {
      setImporting(false);
    }
  };

  const runAction = (action: PendingAction) => setPending(action);

  const handleSortChange = (nextSort: string, nextOrder: SortOrder) => {
    setSort(nextSort);
    setOrder(nextOrder);
    setPage(1);
  };

  const confirmPending = async () => {
    if (!pending) return;
    setPendingLoading(true);
    try {
      await pending.run();
      setPending(null);
    } finally {
      setPendingLoading(false);
    }
  };

  const toggleClient = async (client: Client, enabled: boolean) => {
    try {
      await api.post(`/api/clients/${client.id}/${enabled ? 'enable' : 'disable'}`);
      notifySuccess(`Клиент «${client.username}» ${enabled ? 'включён' : 'отключён'}`);
      await invalidate();
    } catch (err) {
      notifyError(err instanceof Error ? err.message : 'Не удалось изменить клиента');
    }
  };

  const deleteClient = (client: Client) => {
    runAction({
      title: 'Удалить клиента?',
      description: `Клиент «${client.username}» будет удалён из telemt и базы. Действие необратимо.`,
      danger: true,
      run: async () => {
        await api.del(`/api/clients/${client.id}`);
        notifySuccess(`Клиент «${client.username}» удалён`);
        await invalidate();
      },
    });
  };

  const bulk = (action: string, label: string) => {
    const ids = [...selected];
    runAction({
      title: `${label}?`,
      description: `Будет обработано клиентов: ${ids.length}.`,
      danger: action === 'delete',
      run: async () => {
        const result = await api.post<{ results: Array<{ ok: boolean; username?: string; error?: string }> }>('/api/clients/bulk', {
          ids,
          action,
        });
        const failed = result.results.filter((item) => !item.ok).length;
        if (failed > 0) {
          notifyError(`Не удалось обработать: ${failed}. Остальные изменения применены.`);
        } else {
          notifySuccess(`Действие «${label}» выполнено для ${ids.length} клиентов`);
        }
        clear();
        await invalidate();
      },
    });
  };

  const columns = useMemo<Column<Client>[]>(
    () => [
      {
        key: 'select',
        title: (
          <Checkbox
            checked={allSelected}
            onUpdate={() => toggleAll(rows.map((row) => row.id))}
            aria-label="Выбрать всех на странице"
          />
        ),
        render: (client) => (
          <Checkbox checked={selected.has(client.id)} onUpdate={() => toggle(client.id)} aria-label={`Выбрать ${client.username}`} />
        ),
      },
      {
        key: 'username',
        title: 'Клиент',
        sortKey: 'username',
        render: (client) => (
          <Link to={`/clients/${client.id}`} className="table-link">
            {client.username}
          </Link>
        ),
      },
      { key: 'status', title: 'Статус', sortKey: 'enabled', render: (client) => <EnabledBadge enabled={client.enabled} /> },
      {
        key: 'traffic_today',
        title: 'Трафик сегодня',
        sortKey: 'traffic_today',
        align: 'right',
        hideOnMobile: true,
        render: (client) => formatBytes(client.traffic_today),
      },
      {
        key: 'traffic_total',
        title: 'Трафик всего',
        sortKey: 'traffic_total',
        align: 'right',
        hideOnMobile: true,
        render: (client) => formatBytes(client.traffic_total),
      },
      {
        key: 'last_seen',
        title: 'Последняя активность',
        sortKey: 'last_seen',
        hideOnMobile: true,
        render: (client) => formatDateTime(client.last_seen_at),
      },
      {
        key: 'unique_ips',
        title: 'Всего IP',
        sortKey: 'unique_ips',
        align: 'right',
        hideOnMobile: true,
        render: (client) => formatNumber(client.unique_ips),
      },
      {
        key: 'active_unique_ips',
        title: 'Активные IP',
        sortKey: 'active_unique_ips',
        align: 'center',
        hideOnMobile: true,
        render: (client) => {
          const ips = client.active_ips ?? [];
          if (ips.length === 0) return formatNumber(client.active_unique_ips);
          return (
            <div className="active-ips-cell" title={ips.join(', ')}>
              <span>{formatNumber(client.active_unique_ips)}</span>
              <span className="active-ips-cell__list mono">
                {ips.map((ip) => (
                  <span key={ip}>{ip}</span>
                ))}
              </span>
            </div>
          );
        },
      },
      {
        key: 'current_connections',
        title: 'TCP',
        sortKey: 'current_connections',
        align: 'right',
        hideOnMobile: true,
        render: (client) => formatNumber(client.current_connections),
      },
      {
        key: 'quota',
        title: 'Квота',
        sortKey: 'quota',
        align: 'right',
        hideOnMobile: true,
        render: (client) => formatBytes(client.quota.used_bytes),
      },
      {
        key: 'actions',
        title: '',
        align: 'right',
        render: (client) =>
          isAdmin ? (
            <div className="row-actions">
              <Button view="flat" size="s" onClick={() => void toggleClient(client, !client.enabled)}>
                {client.enabled ? 'Отключить' : 'Включить'}
              </Button>
              <Button view="flat" size="s" onClick={() => deleteClient(client)} aria-label={`Удалить ${client.username}`}>
                Удалить
              </Button>
            </div>
          ) : null,
      },
    ],
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [rows, selected, allSelected, isAdmin],
  );

  return (
    <div className="page">
      <PageHeader
        title="Клиенты"
        description="Пользователи telemt, их лимиты, устройства и география подключений."
        crumbs={[{ label: 'Главная' }, { label: 'Клиенты' }]}
        actions={
          <div className="page-actions">
            {isAdmin && (
              <Button view="outlined" onClick={() => void downloadFile('/api/clients/export.csv')}>
                Экспорт CSV
              </Button>
            )}
            {isAdmin && (
              <>
                <Button view="outlined" loading={importing} onClick={() => importInputRef.current?.click()}>
                  Импорт
                </Button>
                <input
                  ref={importInputRef}
                  type="file"
                  accept=".csv,.json,text/csv,application/json"
                  style={{ display: 'none' }}
                  onChange={(event) => void importClients(event)}
                />
              </>
            )}
            {isAdmin && <CreateClientButton onCreated={() => void invalidate()} />}
          </div>
        }
      />

      <section className="kpi-grid" aria-label="Ключевые показатели">
        <KpiTile label="Всего клиентов" value={formatNumber(clientsTotal)} hint={`${formatNumber(clientsEnabled)} активных`} />
        <KpiTile label="Трафик" value={formatBytes(trafficTotal)} hint="Всего" />
        <KpiTile label="Трафик сегодня" value={formatBytes(trafficToday)} hint="За текущий день" />
      </section>

      <section className="filters" aria-label="Фильтры клиентов">
        <TextInput
          placeholder="Поиск по имени"
          value={searchInput}
          onUpdate={(value) => {
            setSearchInput(value);
            setPage(1);
          }}
          hasClear
          className="filters__search"
        />
        <Select
          value={[enabledFilter]}
          onUpdate={(value) => {
            setEnabledFilter(value[0] ?? 'all');
            setPage(1);
          }}
          options={[
            { value: 'all', content: 'Все статусы' },
            { value: 'true', content: 'Активные' },
            { value: 'false', content: 'Отключённые' },
          ]}
          width="auto"
        />
        <Select
          value={[sort]}
          onUpdate={(value) => {
            setSort(value[0] ?? 'username');
            setPage(1);
          }}
          options={[
            { value: 'username', content: 'По имени' },
            { value: 'enabled', content: 'По статусу' },
            { value: 'traffic_today', content: 'По трафику сегодня' },
            { value: 'traffic_total', content: 'По трафику всего' },
            { value: 'last_seen', content: 'По активности' },
            { value: 'unique_ips', content: 'По всего IP' },
            { value: 'active_unique_ips', content: 'По активным IP' },
            { value: 'current_connections', content: 'По TCP' },
            { value: 'quota', content: 'По квоте' },
            { value: 'created_at', content: 'По дате создания' },
            { value: 'updated_at', content: 'По дате изменения' },
          ]}
          width="auto"
        />
        <Select
          value={[order]}
          onUpdate={(value) => {
            setOrder((value[0] as SortOrder | undefined) ?? 'asc');
            setPage(1);
          }}
          options={[
            { value: 'asc', content: 'По возрастанию' },
            { value: 'desc', content: 'По убыванию' },
          ]}
          width="auto"
        />
      </section>

      {clientsQuery.isLoading && <LoadingBlock text="Загрузка клиентов…" />}
      {clientsQuery.isError && <ErrorBlock error={clientsQuery.error} onRetry={() => void clientsQuery.refetch()} />}
      {clientsQuery.data && (
        <>
          <DataTable
            columns={columns}
            rows={rows}
            rowKey={(row) => row.id}
            caption="Список клиентов"
            sort={sort}
            order={order}
            onSortChange={handleSortChange}
            empty={
              <EmptyBlock
                title="Клиентов пока нет"
                description="Создайте первого клиента, чтобы получить ссылку и QR-код для подключения."
                action={isAdmin ? <CreateClientButton onCreated={() => void invalidate()} /> : undefined}
              />
            }
          />
          <div className="pagination">
            <Button view="outlined" size="s" disabled={page <= 1} onClick={() => setPage((p) => Math.max(1, p - 1))}>
              Назад
            </Button>
            <span>
              Страница {page} из {totalPages} · всего {formatNumber(total)}
            </span>
            <Button view="outlined" size="s" disabled={page >= totalPages} onClick={() => setPage((p) => p + 1)}>
              Вперёд
            </Button>
          </div>
        </>
      )}

      {selected.size > 0 && (
        <div className="bulk-panel" role="region" aria-label="Массовые действия">
          <span>Выбрано: {selected.size}</span>
          <Button view="outlined" size="s" onClick={() => bulk('enable', 'Включить')}>
            Включить
          </Button>
          <Button view="outlined" size="s" onClick={() => bulk('disable', 'Отключить')}>
            Отключить
          </Button>
          <Button view="outlined" size="s" onClick={() => bulk('reset_quota', 'Сбросить квоту')}>
            Сбросить квоту
          </Button>
          <Button view="outlined" size="s" onClick={() => bulk('rotate', 'Перевыпустить секреты')}>
            Перевыпустить секреты
          </Button>
          <Button view="outlined" size="s" onClick={() => bulk('delete', 'Удалить')}>
            Удалить
          </Button>
          <Button view="flat" size="s" onClick={clear}>
            Снять выбор
          </Button>
        </div>
      )}

      <ConfirmDialog
        open={pending !== null}
        title={pending?.title ?? ''}
        description={pending?.description}
        danger={pending?.danger}
        loading={pendingLoading}
        confirmLabel={pending?.danger ? 'Удалить' : 'Подтвердить'}
        onClose={() => setPending(null)}
        onConfirm={() => void confirmPending()}
      />
    </div>
  );
}
