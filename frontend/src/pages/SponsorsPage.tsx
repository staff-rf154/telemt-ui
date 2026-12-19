import { useEffect, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Button, Card, Dialog, Label, Switch, TextInput } from '@gravity-ui/uikit';
import { api, ApiError } from '../api/client';
import type {
  LinkSettingsResponse,
  RotationResult,
  Sponsor,
  SponsorAssignment,
  SponsorImpression,
  SponsorSettings,
  SponsorSettingsResponse,
  SponsorStatsResponse,
} from '../api/types';
import { useAuth } from '../auth/AuthContext';
import { PageHeader } from '../components/PageHeader';
import { Field } from '../components/Field';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { DataTable, type Column } from '../components/DataTable';
import { EmptyBlock, ErrorBlock, LoadingBlock } from '../components/States';
import { KpiTile } from '../components/KpiTile';
import { formatDateTime, formatNumber } from '../lib/format';
import { notifyError, notifySuccess } from '../lib/toaster';

const today = () => new Date().toISOString().slice(0, 10);

export function SponsorsPage() {
  return (
    <div className="page">
      <PageHeader
        title="Спонсоры"
        description="Рекламные ad-теги, ежедневная ротация по клиентам и учёт показов."
        crumbs={[{ label: 'Главная' }, { label: 'Спонсоры' }]}
      />
      <div className="stack">
        <StatsCard />
        <SettingsCard />
        <SponsorsCard />
        <BotSetupCard />
        <AssignmentsCard />
        <ImpressionsCard />
      </div>
    </div>
  );
}

function StatsCard() {
  const statsQuery = useQuery({
    queryKey: ['sponsor-stats'],
    queryFn: () => api.get<SponsorStatsResponse>('/api/sponsors/stats'),
    refetchInterval: 60_000,
  });
  const stats = statsQuery.data;
  return (
    <div className="kpi-grid">
      <KpiTile label="Показов сегодня" value={formatNumber(stats?.today ?? 0)} hint={stats?.day} />
      <KpiTile label="Показов всего" value={formatNumber(stats?.all_time ?? 0)} />
      <KpiTile label="Активных назначений" value={formatNumber(stats?.active_assignments ?? 0)} tone="success" />
      <KpiTile label="Включённых спонсоров" value={formatNumber(stats?.enabled_sponsors ?? 0)} />
    </div>
  );
}

function SettingsCard() {
  const { isAdmin } = useAuth();
  const queryClient = useQueryClient();
  const settingsQuery = useQuery({
    queryKey: ['sponsor-settings'],
    queryFn: () => api.get<SponsorSettings>('/api/sponsors/settings'),
  });
  const [enabled, setEnabled] = useState(false);
  const [intervalHours, setIntervalHours] = useState('24');
  const [globalTag, setGlobalTag] = useState('');
  const [useMiddleProxy, setUseMiddleProxy] = useState(false);
  const [applyToTelemt, setApplyToTelemt] = useState(true);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);
  const [rotating, setRotating] = useState(false);

  useEffect(() => {
    const s = settingsQuery.data;
    if (!s) return;
    setEnabled(s.enabled);
    setIntervalHours(String(Math.max(1, Math.round(s.interval_secs / 3600))));
    setGlobalTag(s.global_ad_tag);
    setUseMiddleProxy(s.use_middle_proxy);
    setApplyToTelemt(s.apply_to_telemt);
  }, [settingsQuery.data]);

  const save = async () => {
    setSaving(true);
    setFields({});
    try {
      const res = await api.put<SponsorSettingsResponse>('/api/sponsors/settings', {
        enabled,
        interval_secs: Math.round(Number(intervalHours) * 3600),
        global_ad_tag: globalTag.trim(),
        use_middle_proxy: useMiddleProxy,
        apply_to_telemt: applyToTelemt,
      });
      notifySuccess('Настройки спонсоров сохранены');
      if (applyToTelemt && !res.applied && res.warnings?.length) {
        notifyError(res.warnings.join('; '));
      }
      if (res.restart_required) {
        notifySuccess('Для применения требуется перезапуск telemt');
      }
      await queryClient.invalidateQueries({ queryKey: ['sponsor-settings'] });
    } catch (err) {
      if (err instanceof ApiError) {
        setFields(err.fields ?? {});
        notifyError(err.message);
      } else {
        notifyError('Не удалось сохранить настройки');
      }
    } finally {
      setSaving(false);
    }
  };

  const rotate = async () => {
    setRotating(true);
    try {
      const res = await api.post<RotationResult>('/api/sponsors/rotate');
      notifySuccess(`Ротация выполнена: ${res.assignments} назначений`);
      if (res.errors?.length) notifyError(`Ошибок: ${res.errors.length}`);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['sponsor-settings'] }),
        queryClient.invalidateQueries({ queryKey: ['sponsor-assignments'] }),
        queryClient.invalidateQueries({ queryKey: ['sponsor-stats'] }),
        queryClient.invalidateQueries({ queryKey: ['sponsor-impressions'] }),
      ]);
    } catch (err) {
      notifyError(err instanceof Error ? err.message : 'Не удалось выполнить ротацию');
    } finally {
      setRotating(false);
    }
  };

  const settings = settingsQuery.data;

  return (
    <Card view="filled" padding="l" className="panel">
      <div className="panel__head">
        <h2 className="panel__title">Настройки ротации</h2>
        <div className="row-actions">
          <Label theme={enabled ? 'success' : 'unknown'} size="s">
            {enabled ? 'Включена' : 'Выключена'}
          </Label>
          <Button view="outlined" size="s" onClick={() => void rotate()} loading={rotating} disabled={!isAdmin}>
            Ротировать сейчас
          </Button>
        </div>
      </div>

      {settingsQuery.isLoading && <LoadingBlock text="Загрузка настроек…" />}
      {settingsQuery.isError && <ErrorBlock error={settingsQuery.error} />}

      {settings && (
        <div className="form">
          <div className="switch-row">
            <Switch checked={enabled} onUpdate={setEnabled} disabled={!isAdmin} content="Ежедневная ротация ad-тегов" />
          </div>
          <div className="grid-2">
            <Field label="Интервал, часов" error={fields.interval_secs} hint="От 1 до 720 часов">
              <TextInput value={intervalHours} onUpdate={setIntervalHours} type="number" disabled={!isAdmin} />
            </Field>
            <Field label="Глобальный ad_tag" error={fields.global_ad_tag} hint="32 hex-символа; пусто — не менять general.ad_tag">
              <TextInput
                value={globalTag}
                onUpdate={setGlobalTag}
                disabled={!isAdmin}
                placeholder="1234567890abcdef1234567890abcdef"
              />
            </Field>
          </div>
          <div className="switch-row">
            <Switch
              checked={useMiddleProxy}
              onUpdate={setUseMiddleProxy}
              disabled={!isAdmin}
              content="general.use_middle_proxy"
            />
          </div>
          <div className="switch-row">
            <Switch
              checked={applyToTelemt}
              onUpdate={setApplyToTelemt}
              disabled={!isAdmin}
              content="Применять глобальные настройки в telemt"
            />
          </div>
          <dl className="details">
            <div>
              <dt>Последняя ротация</dt>
              <dd>{formatDateTime(settings.last_rotated_at)}</dd>
            </div>
            <div>
              <dt>Изменено</dt>
              <dd>
                {formatDateTime(settings.updated_at)}
                {settings.updated_by ? ` · ${settings.updated_by}` : ''}
              </dd>
            </div>
          </dl>
          {isAdmin && (
            <div className="form__actions">
              <Button view="action" onClick={() => void save()} loading={saving}>
                Сохранить настройки
              </Button>
            </div>
          )}
        </div>
      )}
    </Card>
  );
}

function SponsorsCard() {
  const { isAdmin } = useAuth();
  const queryClient = useQueryClient();
  const sponsorsQuery = useQuery({
    queryKey: ['sponsors'],
    queryFn: () => api.get<{ sponsors: Sponsor[] }>('/api/sponsors'),
  });
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<Sponsor | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<Sponsor | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [saving, setSaving] = useState(false);
  const [fields, setFields] = useState<Record<string, string>>({});

  const [name, setName] = useState('');
  const [adTag, setAdTag] = useState('');
  const [channel, setChannel] = useState('');
  const [enabled, setEnabled] = useState(true);

  const openCreate = () => {
    setEditing(null);
    setName('');
    setAdTag('');
    setChannel('');
    setEnabled(true);
    setFields({});
    setDialogOpen(true);
  };

  const openEdit = (sp: Sponsor) => {
    setEditing(sp);
    setName(sp.name);
    setAdTag(sp.ad_tag);
    setChannel(sp.channel);
    setEnabled(sp.enabled);
    setFields({});
    setDialogOpen(true);
  };

  const save = async () => {
    setSaving(true);
    setFields({});
    try {
      const body = { name, ad_tag: adTag.trim(), channel, enabled };
      const saved = editing
        ? await api.put<Sponsor>(`/api/sponsors/${editing.id}`, body)
        : await api.post<Sponsor>('/api/sponsors', body);
      notifySuccess(editing ? 'Спонсор сохранён' : 'Спонсор добавлен');
      if (saved.apply) {
        if (saved.apply.assignments > 0) {
          notifySuccess(`ad_tag применён клиентам: ${saved.apply.applied} из ${saved.apply.assignments}`);
        }
        if (saved.apply.warnings?.length) notifyError(saved.apply.warnings.join('; '));
        if (saved.apply.errors?.length) {
          notifyError(`Не удалось применить ${saved.apply.errors.length} клиентам: ${saved.apply.errors[0]}`);
        }
        if (saved.apply.restart_required) notifySuccess('Для применения требуется перезапуск telemt');
      }
      setDialogOpen(false);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['sponsors'] }),
        queryClient.invalidateQueries({ queryKey: ['sponsor-settings'] }),
        queryClient.invalidateQueries({ queryKey: ['sponsor-assignments'] }),
        queryClient.invalidateQueries({ queryKey: ['sponsor-stats'] }),
        queryClient.invalidateQueries({ queryKey: ['sponsor-impressions'] }),
      ]);
    } catch (err) {
      if (err instanceof ApiError) {
        setFields(err.fields ?? {});
        notifyError(err.message);
      } else {
        notifyError('Не удалось сохранить спонсора');
      }
    } finally {
      setSaving(false);
    }
  };

  const remove = async () => {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await api.del(`/api/sponsors/${deleteTarget.id}`);
      notifySuccess('Спонсор удалён');
      setDeleteTarget(null);
      await queryClient.invalidateQueries({ queryKey: ['sponsors'] });
      await queryClient.invalidateQueries({ queryKey: ['sponsor-stats'] });
    } catch (err) {
      notifyError(err instanceof Error ? err.message : 'Не удалось удалить спонсора');
    } finally {
      setDeleting(false);
    }
  };

  const columns: Column<Sponsor>[] = [
    { key: 'name', title: 'Название', render: (sp) => sp.name },
    {
      key: 'ad_tag',
      title: 'ad_tag',
      render: (sp) => <span className="mono">{sp.ad_tag}</span>,
      hideOnMobile: true,
    },
    { key: 'channel', title: 'Канал', render: (sp) => sp.channel || '—', hideOnMobile: true },
    {
      key: 'enabled',
      title: 'Статус',
      render: (sp) => (
        <Label theme={sp.enabled ? 'success' : 'unknown'} size="s">
          {sp.enabled ? 'Активен' : 'Выключен'}
        </Label>
      ),
    },
    {
      key: 'actions',
      title: '',
      align: 'right',
      render: (sp) => (
        <div className="row-actions">
          <Button view="outlined" size="s" disabled={!isAdmin} onClick={() => openEdit(sp)}>
            Изменить
          </Button>
          <Button view="outlined-danger" size="s" disabled={!isAdmin} onClick={() => setDeleteTarget(sp)}>
            Удалить
          </Button>
        </div>
      ),
    },
  ];

  return (
    <Card view="filled" padding="l" className="panel">
      <div className="panel__head">
        <h2 className="panel__title">Пул ad-тегов</h2>
        {isAdmin && (
          <Button view="action" size="s" onClick={openCreate}>
            Добавить спонсора
          </Button>
        )}
      </div>

      {sponsorsQuery.isLoading && <LoadingBlock text="Загрузка спонсоров…" />}
      {sponsorsQuery.isError && <ErrorBlock error={sponsorsQuery.error} />}
      {sponsorsQuery.data && (
        <DataTable
          columns={columns}
          rows={sponsorsQuery.data.sponsors}
          rowKey={(sp) => sp.id}
          caption="Спонсоры"
          empty={
            <EmptyBlock
              title="Спонсоров нет"
              description="Добавьте ad_tag из @MTProxybot, чтобы начать ротацию."
              action={
                isAdmin ? (
                  <Button view="action" onClick={openCreate}>
                    Добавить спонсора
                  </Button>
                ) : undefined
              }
            />
          }
        />
      )}

      <Dialog open={dialogOpen} onOpenChange={(value) => !value && setDialogOpen(false)} maxWidth="m">
        <Dialog.Header caption={editing ? 'Изменить спонсора' : 'Новый спонсор'} />
        <Dialog.Body>
          <div className="form">
            <Field label="Название" error={fields.name}>
              <TextInput value={name} onUpdate={setName} placeholder="Рекламодатель" />
            </Field>
            <Field label="ad_tag" error={fields.ad_tag} hint="32 hex-символа из @MTProxybot">
              <TextInput value={adTag} onUpdate={setAdTag} placeholder="1234567890abcdef1234567890abcdef" />
            </Field>
            <Field label="Канал / ссылка" error={fields.channel}>
              <TextInput value={channel} onUpdate={setChannel} placeholder="@channel" />
            </Field>
            <div className="switch-row">
              <Switch checked={enabled} onUpdate={setEnabled} content="Участвует в ротации" />
            </div>
          </div>
        </Dialog.Body>
        <Dialog.Footer
          textButtonApply={editing ? 'Сохранить' : 'Добавить'}
          textButtonCancel="Отмена"
          onClickButtonApply={() => void save()}
          onClickButtonCancel={() => setDialogOpen(false)}
          propsButtonApply={{ view: 'action', loading: saving }}
        />
      </Dialog>

      <ConfirmDialog
        open={deleteTarget !== null}
        title="Удалить спонсора?"
        description={
          <>
            Спонсор <span className="mono">{deleteTarget?.name}</span> будет удалён вместе с назначениями и статистикой
            показов.
          </>
        }
        danger
        loading={deleting}
        confirmLabel="Удалить"
        onClose={() => setDeleteTarget(null)}
        onConfirm={() => void remove()}
      />
    </Card>
  );
}

function secretFromLink(link?: string): string {
  if (!link) return '';
  try {
    return new URL(link).searchParams.get('secret') ?? '';
  } catch {
    return '';
  }
}

function BotSetupCard() {
  const { isAdmin } = useAuth();
  const sponsorsQuery = useQuery({
    queryKey: ['sponsors'],
    queryFn: () => api.get<{ sponsors: Sponsor[] }>('/api/sponsors'),
  });
  const linksQuery = useQuery({
    queryKey: ['link-settings'],
    queryFn: () => api.get<LinkSettingsResponse>('/api/settings/links'),
  });

  if (!isAdmin) return null;

  const links = linksQuery.data;
  const host = links?.effective.Host ?? '';
  const port = links?.effective.Port ?? 443;
  const secret = secretFromLink(links?.preview);
  const sponsors = (sponsorsQuery.data?.sponsors ?? []).filter((sp) => sp.enabled);

  const copy = async (label: string, value: string) => {
    try {
      await navigator.clipboard.writeText(value);
      notifySuccess(`${label} скопировано`);
    } catch {
      notifyError('Не удалось скопировать');
    }
  };

  return (
    <Card view="filled" padding="l" className="panel">
      <div className="panel__head">
        <h2 className="panel__title">Данные для @MTProxybot</h2>
        <Label theme="warning" size="s">
          привязка вручную
        </Label>
      </div>
      <p className="hint">
        У @MTProxybot нет API: регистрацию прокси и привязку спонсорского канала нужно выполнить в боте вручную.
        Серверная часть применяется автоматически — эти данные можно скопировать в чат с ботом.
      </p>
      {linksQuery.isLoading && <LoadingBlock text="Загрузка адреса и секрета…" />}
      {linksQuery.isError && <ErrorBlock error={linksQuery.error} />}
      {links && (
        <dl className="details">
          <div>
            <dt>Server (IP/хост)</dt>
            <dd className="mono">{host || '—'}</dd>
          </div>
          <div>
            <dt>Port</dt>
            <dd className="mono">{port}</dd>
          </div>
          <div>
            <dt>Secret</dt>
            <dd className="mono">{secret || '—'}</dd>
          </div>
        </dl>
      )}
      {links && !secret && (
        <p className="hint">
          Secret недоступен: нужен admin и хотя бы один клиент с secret. Адрес и порт можно взять из настроек
          подключения.
        </p>
      )}
      {sponsors.length === 0 ? (
        <EmptyBlock title="Нет активных спонсоров" description="Добавьте канал и ad_tag из @MTProxybot." />
      ) : (
        <div className="stack">
          {sponsors.map((sp) => {
            const payload = [
              `Server: ${host || '—'}`,
              `Port: ${port}`,
              `Secret: ${secret || '—'}`,
              `Канал: ${sp.channel || '—'}`,
              `ad_tag: ${sp.ad_tag}`,
            ].join('\n');
            return (
              <div key={sp.id} className="secret-box">
                <div className="stack">
                  <span className="mono">{sp.channel || '—'}</span>
                  <span className="mono">{sp.ad_tag}</span>
                </div>
                <Button view="outlined" size="s" onClick={() => void copy('Данные для бота', payload)}>
                  Копировать данные
                </Button>
              </div>
            );
          })}
        </div>
      )}
      <p className="hint">
        Далее в @MTProxybot: /myproxies → выбрать прокси → «Set up a sponsored channel» → отправить канал. Бот
        подтвердит тот же ad_tag; показы появятся у клиентов, которые ходят через прокси, с задержкой.
      </p>
    </Card>
  );
}

function AssignmentsCard() {
  const query = useQuery({
    queryKey: ['sponsor-assignments'],
    queryFn: () => api.get<{ assignments: SponsorAssignment[] }>('/api/sponsors/assignments'),
    refetchInterval: 60_000,
  });

  const columns: Column<SponsorAssignment>[] = [
    { key: 'username', title: 'Клиент', render: (a) => <span className="mono">{a.username || a.client_id}</span> },
    { key: 'sponsor', title: 'Спонсор', render: (a) => a.sponsor_name || '—' },
    {
      key: 'ad_tag',
      title: 'ad_tag',
      render: (a) => <span className="mono">{a.ad_tag}</span>,
      hideOnMobile: true,
    },
    { key: 'assigned', title: 'Назначен', render: (a) => formatDateTime(a.assigned_at), hideOnMobile: true },
    { key: 'until', title: 'До', render: (a) => formatDateTime(a.until_at), hideOnMobile: true },
  ];

  return (
    <Card view="filled" padding="l" className="panel">
      <div className="panel__head">
        <h2 className="panel__title">Кому какой показ</h2>
        <Label size="s">{query.data?.assignments.length ?? 0} клиентов</Label>
      </div>
      {query.isLoading && <LoadingBlock text="Загрузка назначений…" />}
      {query.isError && <ErrorBlock error={query.error} />}
      {query.data && (
        <DataTable
          columns={columns}
          rows={query.data.assignments}
          rowKey={(a) => a.client_id}
          caption="Активные назначения спонсоров"
          empty={<EmptyBlock title="Назначений нет" description="Выполните ротацию, чтобы назначить ad_tag клиентам." />}
        />
      )}
    </Card>
  );
}

function ImpressionsCard() {
  const [day, setDay] = useState(today());
  const query = useQuery({
    queryKey: ['sponsor-impressions', day],
    queryFn: () => api.get<{ impressions: SponsorImpression[] }>(`/api/sponsors/impressions?day=${encodeURIComponent(day)}`),
  });

  const columns: Column<SponsorImpression>[] = [
    { key: 'username', title: 'Клиент', render: (im) => <span className="mono">{im.username || im.client_id}</span> },
    { key: 'sponsor', title: 'Спонсор', render: (im) => im.sponsor_name || '—' },
    { key: 'impressions', title: 'Показов', align: 'right', render: (im) => formatNumber(im.impressions) },
    { key: 'last', title: 'Последний', render: (im) => formatDateTime(im.last_seen), hideOnMobile: true },
  ];

  return (
    <Card view="filled" padding="l" className="panel">
      <div className="panel__head">
        <h2 className="panel__title">Показы</h2>
        <div className="row-actions">
          <input type="date" className="native-input" value={day} onChange={(e) => setDay(e.target.value)} />
        </div>
      </div>
      {query.isLoading && <LoadingBlock text="Загрузка показов…" />}
      {query.isError && <ErrorBlock error={query.error} />}
      {query.data && (
        <DataTable
          columns={columns}
          rows={query.data.impressions}
          rowKey={(im) => `${im.sponsor_id}:${im.client_id}`}
          caption="Показы за день"
          empty={<EmptyBlock title="Показов нет" description="Показы фиксируются при активности клиента с назначенным ad_tag." />}
        />
      )}
    </Card>
  );
}
