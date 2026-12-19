import { useEffect, useMemo, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Alert, Button, Card, Dialog, Label, Switch, TextInput } from '@gravity-ui/uikit';
import { api, ApiError } from '../api/client';
import type {
  AuditEvent,
  Client,
  ClientIP,
  ClientIPsResponse,
  ClientTrafficResponse,
  ClientBody,
} from '../api/types';
import { useAuth } from '../auth/AuthContext';
import { PageHeader } from '../components/PageHeader';
import { LoadingBlock, ErrorBlock, EmptyBlock } from '../components/States';
import { EnabledBadge } from '../components/Badges';
import { GeoIpBadge } from '../components/GeoIpBadge';
import { DataTable, type Column } from '../components/DataTable';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { CopyButton } from '../components/CopyButton';
import { QrCard } from '../components/QrCard';
import { Field } from '../components/Field';
import { formToLimits, limitsToForm, parseTrusted, validateLimitsForm, type LimitsForm } from '../lib/clients';
import { formatBytes, formatDate, formatDateTime, formatNumber, fromRFC3339, toRFC3339 } from '../lib/format';
import { notifyError, notifySuccess } from '../lib/toaster';

type Tab = 'overview' | 'devices' | 'limits' | 'audit';

const tabs: Array<{ id: Tab; title: string }> = [
  { id: 'overview', title: 'Обзор' },
  { id: 'devices', title: 'Устройства' },
  { id: 'limits', title: 'Лимиты' },
  { id: 'audit', title: 'Аудит' },
];

export function ClientPage() {
  const { id = '' } = useParams();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { isAdmin } = useAuth();
  const [tab, setTab] = useState<Tab>('overview');
  const [confirm, setConfirm] = useState<'delete' | 'rotate' | null>(null);
  const [confirmLoading, setConfirmLoading] = useState(false);
  const [revealed, setRevealed] = useState<{ secret?: string; link?: string } | null>(null);

  const clientQuery = useQuery({
    queryKey: ['client', id],
    queryFn: () => api.get<Client>(`/api/clients/${id}`),
    enabled: Boolean(id),
  });

  const linkQuery = useQuery({
    queryKey: ['client-link', id],
    queryFn: () => api.get<{ link: string }>(`/api/clients/${id}/link`),
    enabled: Boolean(id) && isAdmin,
    retry: false,
  });

  const client = clientQuery.data;

  const invalidate = async () => {
    await queryClient.invalidateQueries({ queryKey: ['client', id] });
    await queryClient.invalidateQueries({ queryKey: ['clients'] });
    await queryClient.invalidateQueries({ queryKey: ['client-link', id] });
  };

  const doDelete = async () => {
    if (!client) return;
    setConfirmLoading(true);
    try {
      await api.del(`/api/clients/${client.id}`);
      notifySuccess(`Клиент «${client.username}» удалён`);
      navigate('/');
    } catch (err) {
      notifyError(err instanceof Error ? err.message : 'Не удалось удалить клиента');
    } finally {
      setConfirmLoading(false);
      setConfirm(null);
    }
  };

  const doRotate = async () => {
    if (!client) return;
    setConfirmLoading(true);
    try {
      const result = await api.post<{ secret: string; link: string }>(`/api/clients/${client.id}/rotate`);
      notifySuccess('Секрет перевыпущен. Обновите ссылку у клиента.');
      setRevealed({ secret: result.secret, link: result.link });
      await invalidate();
    } catch (err) {
      notifyError(err instanceof Error ? err.message : 'Не удалось перевыпустить секрет');
    } finally {
      setConfirmLoading(false);
      setConfirm(null);
    }
  };

  const revealSecret = async () => {
    if (!client) return;
    try {
      const result = await api.get<{ secret: string }>(`/api/clients/${client.id}/secret`);
      setRevealed({ secret: result.secret, link: linkQuery.data?.link });
    } catch (err) {
      notifyError(err instanceof Error ? err.message : 'Не удалось получить секрет');
    }
  };

  const toggleEnabled = async () => {
    if (!client) return;
    try {
      await api.post(`/api/clients/${client.id}/${client.enabled ? 'disable' : 'enable'}`);
      notifySuccess(client.enabled ? 'Клиент отключён' : 'Клиент включён');
      await invalidate();
    } catch (err) {
      notifyError(err instanceof Error ? err.message : 'Не удалось изменить клиента');
    }
  };

  if (clientQuery.isLoading) return <LoadingBlock text="Загрузка клиента…" />;
  if (clientQuery.isError || !client) {
    return (
      <div className="page">
        <ErrorBlock title="Клиент не найден" error={clientQuery.error} onRetry={() => void clientQuery.refetch()} />
        <Link to="/" className="back-link">
          ← К списку клиентов
        </Link>
      </div>
    );
  }

  return (
    <div className="page">
      <PageHeader
        title={client.username}
        crumbs={[{ label: 'Клиенты', to: '/' }, { label: client.username }]}
        description={
          <span className="client-meta">
            <EnabledBadge enabled={client.enabled} />
            <span>Создан {formatDateTime(client.created_at)}</span>
            <span>Последняя активность {formatDateTime(client.last_seen_at)}</span>
          </span>
        }
        actions={
          <div className="page-actions">
            <Button view="outlined" onClick={() => void toggleEnabled()}>
              {client.enabled ? 'Отключить' : 'Включить'}
            </Button>
            {isAdmin && (
              <>
                <Button view="outlined" onClick={() => void revealSecret()}>
                  Показать секрет
                </Button>
                <Button view="outlined" onClick={() => setConfirm('rotate')}>
                  Перевыпустить
                </Button>
                <Button view="outlined" onClick={() => setConfirm('delete')}>
                  Удалить
                </Button>
              </>
            )}
          </div>
        }
      />

      <div className="tabs" role="tablist" aria-label="Разделы клиента">
        {tabs.map((item) => (
          <button
            key={item.id}
            type="button"
            role="tab"
            id={`tab-${item.id}`}
            aria-selected={tab === item.id}
            aria-controls={`panel-${item.id}`}
            className={`tabs__tab${tab === item.id ? ' tabs__tab_active' : ''}`}
            onClick={() => setTab(item.id)}
          >
            {item.title}
          </button>
        ))}
      </div>

      <div role="tabpanel" id={`panel-${tab}`} aria-labelledby={`tab-${tab}`}>
        {tab === 'overview' && <OverviewTab client={client} link={isAdmin ? linkQuery.data?.link : undefined} />}
        {tab === 'devices' && <DevicesTab clientId={client.id} />}
        {tab === 'limits' && <LimitsTab client={client} onSaved={() => void invalidate()} />}
        {tab === 'audit' && <AuditTab clientId={client.id} />}
      </div>

      <ConfirmDialog
        open={confirm !== null}
        title={confirm === 'delete' ? 'Удалить клиента?' : 'Перевыпустить секрет?'}
        description={
          confirm === 'delete'
            ? `Клиент «${client.username}» будет удалён из telemt и базы. Действие необратимо.`
            : 'Старый секрет перестанет работать. Клиенту нужно будет обновить ссылку подключения.'
        }
        danger={confirm === 'delete'}
        loading={confirmLoading}
        confirmLabel={confirm === 'delete' ? 'Удалить' : 'Перевыпустить'}
        onClose={() => setConfirm(null)}
        onConfirm={() => void (confirm === 'delete' ? doDelete() : doRotate())}
      />

      <Dialog open={revealed !== null} onOpenChange={(value) => !value && setRevealed(null)} maxWidth="s">
        <Dialog.Header caption="Секрет клиента" />
        <Dialog.Body>
          <Alert theme="warning" message="Секрет даёт доступ к прокси. Передавайте его только владельцу клиента." />
          <div className="secret-box">
            <code>{revealed?.secret}</code>
            {revealed?.secret && <CopyButton text={revealed.secret} label="Скопировать секрет" size="s" />}
          </div>
          {revealed?.link && <QrCard link={revealed.link} size={168} />}
        </Dialog.Body>
        <Dialog.Footer onClickButtonCancel={() => setRevealed(null)} textButtonCancel="Закрыть" />
      </Dialog>
    </div>
  );
}

function OverviewTab({ client, link }: { client: Client; link?: string }) {
  const trafficQuery = useQuery({
    queryKey: ['client-traffic', client.id],
    queryFn: () => api.get<ClientTrafficResponse>(`/api/clients/${client.id}/traffic?days=30`),
  });
  const traffic = trafficQuery.data;
  const maxDay = useMemo(() => {
    const daily = traffic?.daily ?? [];
    return daily.reduce((max, day) => Math.max(max, day.BytesIn + day.BytesOut), 0);
  }, [traffic]);

  return (
    <div className="stack">
      <div className="grid-2">
        <Card view="filled" padding="l" className="panel">
          <h2 className="panel__title">Профиль</h2>
          <dl className="details">
            <div>
              <dt>Имя</dt>
              <dd>{client.username}</dd>
            </div>
            <div>
              <dt>Статус</dt>
              <dd>
                <EnabledBadge enabled={client.enabled} />
              </dd>
            </div>
            <div>
              <dt>Время активности</dt>
              <dd>
                {client.first_seen_at
                  ? `с ${formatDateTime(client.first_seen_at)} по ${formatDateTime(client.last_seen_at)}`
                  : '—'}
              </dd>
            </div>
            <div>
              <dt>Истекает</dt>
              <dd>{client.expires_at ? formatDateTime(client.expires_at) : 'Бессрочно'}</dd>
            </div>
            <div>
              <dt>AD tag</dt>
              <dd>{client.ad_tag || '—'}</dd>
            </div>
            <div>
              <dt>Заметка</dt>
              <dd>{client.note || '—'}</dd>
            </div>
            <div>
              <dt>Разрешённые IP</dt>
              <dd>{client.trusted && client.trusted.length > 0 ? client.trusted.join(', ') : 'Без ограничений'}</dd>
            </div>
          </dl>
        </Card>

        <Card view="filled" padding="l" className="panel">
          <h2 className="panel__title">Подключение</h2>
          <dl className="details">
            <div>
              <dt>Последний IP</dt>
              <dd>
                <GeoIpBadge countryCode={client.country_code} countryName={client.country_name} operator={client.operator} ip={client.last_ip} />
                {client.last_ip && <span className="mono"> {client.last_ip}</span>}
              </dd>
            </div>
            <div>
              <dt>Всего IP</dt>
              <dd>{formatNumber(client.unique_ips)}</dd>
            </div>
            <div>
              <dt>Активных IP</dt>
              <dd>{formatNumber(client.active_unique_ips)}</dd>
            </div>
            <div>
              <dt>Активных TCP</dt>
              <dd>{formatNumber(client.current_connections)}</dd>
            </div>
            <div>
              <dt>Активные IP</dt>
              <dd>
                {client.active_ips && client.active_ips.length > 0 ? (
                  <span className="mono">{client.active_ips.join(', ')}</span>
                ) : (
                  '—'
                )}
              </dd>
            </div>
            <div>
              <dt>Квота использована</dt>
              <dd>
                {formatBytes(client.quota.used_bytes)}
                {client.limits.data_quota_bytes ? ` из ${formatBytes(client.limits.data_quota_bytes)}` : ''}
              </dd>
            </div>
            <div>
              <dt>Период квоты</dt>
              <dd>{client.quota.period_start ? formatDateTime(client.quota.period_start) : '—'}</dd>
            </div>
          </dl>
          {link ? <QrCard link={link} size={168} /> : <Alert theme="info" message="Ссылка доступна администратору." />}
        </Card>
      </div>

      <Card view="filled" padding="l" className="panel">
        <h2 className="panel__title">Трафик за 30 дней</h2>
        {trafficQuery.isLoading && <LoadingBlock text="Загрузка трафика…" />}
        {trafficQuery.isError && <ErrorBlock error={trafficQuery.error} />}
        {traffic && (
          <>
            <div className="traffic-summary">
              <span>Всего {formatBytes((traffic.totals?.BytesIn ?? 0) + (traffic.totals?.BytesOut ?? 0))}</span>
            </div>
            {(traffic.daily ?? []).length === 0 ? (
              <EmptyBlock title="Данных о трафике пока нет" description="Сборщик заполнит статистику после первых подключений." />
            ) : (
              <div className="bars" role="img" aria-label="График трафика по дням">
                {(traffic.daily ?? []).map((day) => {
                  const value = day.BytesIn + day.BytesOut;
                  const height = maxDay > 0 ? Math.max(4, Math.round((value / maxDay) * 120)) : 4;
                  return (
                    <div key={day.Day} className="bars__item" title={`${day.Day}: ${formatBytes(value)}`}>
                      <div className="bars__bar" style={{ height }} />
                      <span className="bars__label">{day.Day.slice(5)}</span>
                    </div>
                  );
                })}
              </div>
            )}
          </>
        )}
      </Card>
    </div>
  );
}

function DevicesTab({ clientId }: { clientId: string }) {
  const [page, setPage] = useState(1);
  const ipsQuery = useQuery({
    queryKey: ['client-ips', clientId, page],
    queryFn: () => api.get<ClientIPsResponse>(`/api/clients/${clientId}/ips?page=${page}&page_size=50`),
  });

  const columns: Column<ClientIP>[] = [
    { key: 'ip', title: 'IP', render: (row) => <span className="mono">{row.ip ?? '—'}</span> },
    {
      key: 'active',
      title: 'Статус',
      render: (row) =>
        row.active ? (
          <Label theme="success" size="s">
            Активен
          </Label>
        ) : (
          <span style={{ color: 'var(--g-color-text-secondary)' }}>—</span>
        ),
    },
    {
      key: 'geo',
      title: 'Страна · оператор',
      render: (row) => <GeoIpBadge countryCode={row.country_code} countryName={row.country_name} operator={row.operator} />,
    },
    { key: 'asn', title: 'ASN', hideOnMobile: true, render: (row) => (row.asn ? `AS${row.asn}` : '—') },
    { key: 'first', title: 'Первое появление', hideOnMobile: true, render: (row) => formatDateTime(row.first_seen) },
    { key: 'last', title: 'Последнее', render: (row) => formatDateTime(row.last_seen) },
  ];

  const ips = useMemo(
    () => [...(ipsQuery.data?.ips ?? [])].sort((a, b) => Number(Boolean(b.active)) - Number(Boolean(a.active))),
    [ipsQuery.data?.ips],
  );

  if (ipsQuery.isLoading) return <LoadingBlock text="Загрузка устройств…" />;
  if (ipsQuery.isError) return <ErrorBlock error={ipsQuery.error} onRetry={() => void ipsQuery.refetch()} />;
  return (
    <div className="stack">
      <DataTable
        columns={columns}
        rows={ips}
        rowKey={(row) => `${row.ip}-${row.first_seen}`}
        caption="История IP клиента"
        empty={<EmptyBlock title="Устройств пока нет" description="IP-адреса появятся после подключений клиента." />}
      />
      <div className="pagination">
        <Button view="outlined" size="s" disabled={page <= 1} onClick={() => setPage((p) => Math.max(1, p - 1))}>
          Назад
        </Button>
        <span>Страница {page}</span>
        <Button view="outlined" size="s" disabled={ips.length < 50} onClick={() => setPage((p) => p + 1)}>
          Вперёд
        </Button>
      </div>
    </div>
  );
}

function LimitsTab({ client, onSaved }: { client: Client; onSaved: () => void }) {
  const [username, setUsername] = useState(client.username);
  const [note, setNote] = useState(client.note ?? '');
  const [adTag, setAdTag] = useState(client.ad_tag ?? '');
  const [expiresAt, setExpiresAt] = useState(fromRFC3339(client.expires_at));
  const [enabled, setEnabled] = useState(client.enabled);
  const [trusted, setTrusted] = useState((client.trusted ?? []).join('\n'));
  const [limits, setLimits] = useState<LimitsForm>(() => limitsToForm(client.limits));
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    setUsername(client.username);
    setNote(client.note ?? '');
    setAdTag(client.ad_tag ?? '');
    setExpiresAt(fromRFC3339(client.expires_at));
    setEnabled(client.enabled);
    setTrusted((client.trusted ?? []).join('\n'));
    setLimits(limitsToForm(client.limits));
  }, [client]);

  const submit = async () => {
    setError(null);
    const limitErrors = validateLimitsForm(limits);
    if (Object.keys(limitErrors).length > 0) {
      setFields(limitErrors);
      return;
    }
    setFields({});
    setSaving(true);
    const body: ClientBody = {
      username: username.trim(),
      note,
      ad_tag: adTag.trim(),
      expires_at: expiresAt ? toRFC3339(expiresAt) : '',
      enabled,
      trusted: parseTrusted(trusted),
      limits: formToLimits(limits),
    };
    try {
      await api.put(`/api/clients/${client.id}`, body);
      notifySuccess('Изменения клиента сохранены');
      onSaved();
    } catch (err) {
      if (err instanceof ApiError) {
        setFields(err.fields ?? {});
        setError(err.message);
      } else {
        setError('Не удалось сохранить клиента');
      }
    } finally {
      setSaving(false);
    }
  };

  return (
    <Card view="filled" padding="l" className="panel">
      <h2 className="panel__title">Параметры клиента</h2>
      <div className="form">
        <div className="grid-2">
          <Field label="Имя клиента" error={fields.username} hint="Латиница, цифры, _ . -">
            <TextInput value={username} onUpdate={setUsername} />
          </Field>
          <Field label="Заметка">
            <TextInput value={note} onUpdate={setNote} />
          </Field>
          <Field label="AD tag" error={fields.ad_tag} hint="32 hex-символа или пусто">
            <TextInput value={adTag} onUpdate={setAdTag} />
          </Field>
          <Field label="Истекает" error={fields.expires_at} hint="Пусто — бессрочно">
            <input type="datetime-local" className="native-input" value={expiresAt} onChange={(e) => setExpiresAt(e.target.value)} />
          </Field>
        </div>
        <Field label="Разрешённые IP/CIDR" error={fields.trusted} hint="Через запятую или с новой строки">
          <textarea className="native-textarea" rows={3} value={trusted} onChange={(e) => setTrusted(e.target.value)} />
        </Field>
        <div className="grid-2">
          <Field label="TCP-соединений" error={fields.max_tcp_conns}>
            <TextInput value={limits.max_tcp_conns} onUpdate={(v) => setLimits({ ...limits, max_tcp_conns: v })} />
          </Field>
          <Field label="Уникальных IP" error={fields.max_unique_ips}>
            <TextInput value={limits.max_unique_ips} onUpdate={(v) => setLimits({ ...limits, max_unique_ips: v })} />
          </Field>
          <Field label="Квота, байт" error={fields.data_quota_bytes} hint="0 или пусто — без квоты">
            <TextInput value={limits.data_quota_bytes} onUpdate={(v) => setLimits({ ...limits, data_quota_bytes: v })} />
          </Field>
          <Field label="Скорость ↑, бит/с" error={fields.rate_limit_up_bps}>
            <TextInput value={limits.rate_limit_up_bps} onUpdate={(v) => setLimits({ ...limits, rate_limit_up_bps: v })} />
          </Field>
          <Field label="Скорость ↓, бит/с" error={fields.rate_limit_down_bps}>
            <TextInput value={limits.rate_limit_down_bps} onUpdate={(v) => setLimits({ ...limits, rate_limit_down_bps: v })} />
          </Field>
        </div>
        <div className="switch-row">
          <Switch checked={enabled} onUpdate={setEnabled} content="Клиент активен" />
        </div>
        {error && <Alert theme="danger" message={error} />}
        <div className="form__actions">
          <Button view="action" loading={saving} onClick={() => void submit()}>
            Сохранить изменения
          </Button>
        </div>
      </div>
    </Card>
  );
}

function AuditTab({ clientId }: { clientId: string }) {
  const auditQuery = useQuery({
    queryKey: ['client-audit', clientId],
    queryFn: () => api.get<{ events: AuditEvent[] | null; total: number }>(`/api/clients/${clientId}/audit`),
  });
  const columns: Column<AuditEvent>[] = [
    { key: 'ts', title: 'Время', render: (row) => formatDateTime(row.TS) },
    { key: 'action', title: 'Действие', render: (row) => <span className="mono">{row.Action}</span> },
    { key: 'actor', title: 'Автор', hideOnMobile: true, render: (row) => row.ActorUsername || '—' },
    { key: 'geo', title: 'Страна', hideOnMobile: true, render: (row) => row.ActorCountry || '—' },
    { key: 'details', title: 'Детали', render: (row) => row.Details || '—' },
  ];
  if (auditQuery.isLoading) return <LoadingBlock text="Загрузка истории…" />;
  if (auditQuery.isError) return <ErrorBlock error={auditQuery.error} />;
  return (
    <DataTable
      columns={columns}
      rows={auditQuery.data?.events ?? []}
      rowKey={(row) => String(row.ID)}
      caption="История действий по клиенту"
      empty={<EmptyBlock title="История пуста" description="Здесь появятся действия с клиентом." />}
    />
  );
}

export function ClientExpiryHint({ expiresAt }: { expiresAt?: string }) {
  if (!expiresAt) return null;
  return <span className="hint">до {formatDate(expiresAt)}</span>;
}
