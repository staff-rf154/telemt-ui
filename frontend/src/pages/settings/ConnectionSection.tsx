import { useEffect, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Alert, Button, Card, Label, Switch, TextInput } from '@gravity-ui/uikit';
import { api, ApiError } from '../../api/client';
import type { LinkSettingsResponse, TelemtStatus, TelemtStatusResponse } from '../../api/types';
import { useAuth } from '../../auth/AuthContext';
import { Field } from '../../components/Field';
import { SourceBadge } from '../../components/Badges';
import { ConfirmDialog } from '../../components/ConfirmDialog';
import { LoadingBlock, ErrorBlock } from '../../components/States';
import { formatDateTime, formatDuration } from '../../lib/format';
import { notifyError, notifySuccess } from '../../lib/toaster';

export function ConnectionSection() {
  return (
    <div className="stack">
      <TelemtConnection />
      <LinkSettingsCard />
      <PrivacyCard />
    </div>
  );
}

function TelemtConnection() {
  const { isAdmin } = useAuth();
  const queryClient = useQueryClient();
  const [apiUrl, setApiUrl] = useState('');
  const [token, setToken] = useState('');
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [checking, setChecking] = useState(false);
  const [checkResult, setCheckResult] = useState<{ connected: boolean; version?: string; error?: string } | null>(null);
  const [restartOpen, setRestartOpen] = useState(false);
  const [restartLoading, setRestartLoading] = useState(false);

  const settingsQuery = useQuery({
    queryKey: ['telemt-settings'],
    queryFn: () => api.get<TelemtStatus>('/api/settings/telemt'),
  });
  const statusQuery = useQuery({
    queryKey: ['telemt-status'],
    queryFn: () => api.get<TelemtStatusResponse>('/api/telemt/status'),
    refetchInterval: 30_000,
  });

  useEffect(() => {
    if (settingsQuery.data?.api_url) {
      setApiUrl(settingsQuery.data.api_url);
    }
  }, [settingsQuery.data?.api_url]);

  const save = async () => {
    setSaving(true);
    setError(null);
    setFields({});
    try {
      await api.put('/api/settings/telemt', { api_url: apiUrl.trim(), token });
      notifySuccess('Подключение к telemt сохранено');
      setToken('');
      await queryClient.invalidateQueries({ queryKey: ['telemt-settings'] });
      await queryClient.invalidateQueries({ queryKey: ['telemt-status'] });
      await queryClient.invalidateQueries({ queryKey: ['me'] });
    } catch (err) {
      if (err instanceof ApiError) {
        setFields(err.fields ?? {});
        setError(err.message);
      } else {
        setError('Не удалось сохранить подключение');
      }
    } finally {
      setSaving(false);
    }
  };

  const check = async () => {
    setChecking(true);
    setCheckResult(null);
    try {
      const result = await api.post<{ connected: boolean; version?: string; error?: string }>('/api/settings/telemt/check', {
        api_url: apiUrl.trim(),
        token,
      });
      setCheckResult(result);
    } catch (err) {
      setCheckResult({ connected: false, error: err instanceof Error ? err.message : 'Ошибка проверки' });
    } finally {
      setChecking(false);
    }
  };

  const restart = async () => {
    setRestartLoading(true);
    try {
      await api.post('/api/telemt/restart');
      notifySuccess('telemt перезапущен');
      await queryClient.invalidateQueries({ queryKey: ['telemt-status'] });
      setRestartOpen(false);
    } catch (err) {
      notifyError(err instanceof Error ? err.message : 'Не удалось перезапустить telemt');
    } finally {
      setRestartLoading(false);
    }
  };

  const status = statusQuery.data;
  const settings = settingsQuery.data;

  return (
    <Card view="filled" padding="l" className="panel">
      <div className="panel__head">
        <h2 className="panel__title">Подключение к telemt</h2>
        <div className="row-actions">
          <Label theme={status?.telemt.connected ? 'success' : 'danger'} size="s">
            {status?.telemt.connected ? 'Подключено' : 'Нет связи'}
          </Label>
          {isAdmin && (
            <Button view="outlined" size="s" onClick={() => setRestartOpen(true)}>
              Перезапустить telemt
            </Button>
          )}
        </div>
      </div>

      {settingsQuery.isLoading && <LoadingBlock text="Загрузка настроек…" />}
      {settingsQuery.isError && <ErrorBlock error={settingsQuery.error} />}

      {settings && (
        <div className="form">
          <div className="grid-2">
            <Field label="Адрес Control API" error={fields.api_url} hint="Например, http://telemt:8080">
              <TextInput value={apiUrl} onUpdate={setApiUrl} disabled={!isAdmin} placeholder="http://127.0.0.1:8080" />
            </Field>
            <Field label="Токен" error={fields.token} hint={settings.token_set ? 'Токен сохранён. Оставьте пустым, чтобы не менять.' : 'Токен Control API'}>
              <TextInput value={token} onUpdate={setToken} type="password" disabled={!isAdmin} placeholder={settings.token_set ? '••••••••' : ''} />
            </Field>
          </div>
          {isAdmin && (
            <div className="form__actions">
              <Button view="outlined" onClick={() => void check()} loading={checking}>
                Проверить подключение
              </Button>
              <Button view="action" onClick={() => void save()} loading={saving}>
                Сохранить
              </Button>
            </div>
          )}
          {checkResult && (
            <Alert
              theme={checkResult.connected ? 'success' : 'danger'}
              title={checkResult.connected ? 'Подключение работает' : 'Не удалось подключиться'}
              message={checkResult.connected ? `Версия telemt: ${checkResult.version ?? 'неизвестна'}` : checkResult.error}
            />
          )}
          {error && <Alert theme="danger" message={error} />}
        </div>
      )}

      {status && (
        <dl className="details details_bordered">
          <div>
            <dt>Control API</dt>
            <dd className="mono">{status.telemt.api_url || '—'}</dd>
          </div>
          <div>
            <dt>Версия telemt</dt>
            <dd>{status.telemt.version ?? '—'}</dd>
          </div>
          <div>
            <dt>Контейнер</dt>
            <dd>{status.container ? `${status.container.Status}${status.container.Running ? ' · работает' : ''}` : status.container_error || 'Недоступен'}</dd>
          </div>
          {status.system && (
            <>
              <div>
                <dt>Версия UI</dt>
                <dd>{status.system.version}</dd>
              </div>
              <div>
                <dt>Uptime</dt>
                <dd>{formatDuration(status.system.uptime_seconds)}</dd>
              </div>
              <div>
                <dt>Старт процесса</dt>
                <dd>{formatDateTime(status.system.process_started_at_epoch_secs)}</dd>
              </div>
              <div>
                <dt>Перезагрузок конфига</dt>
                <dd>{status.system.config_reload_count}</dd>
              </div>
            </>
          )}
        </dl>
      )}

      <ConfirmDialog
        open={restartOpen}
        title="Перезапустить telemt?"
        description="Активные подключения будут кратковременно прерваны."
        loading={restartLoading}
        confirmLabel="Перезапустить"
        onClose={() => setRestartOpen(false)}
        onConfirm={() => void restart()}
      />
    </Card>
  );
}

function LinkSettingsCard() {
  const { isAdmin } = useAuth();
  const queryClient = useQueryClient();
  const [host, setHost] = useState('');
  const [port, setPort] = useState('');
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const linksQuery = useQuery({
    queryKey: ['link-settings'],
    queryFn: () => api.get<LinkSettingsResponse>('/api/settings/links'),
  });

  useEffect(() => {
    if (!linksQuery.data) return;
    setHost(linksQuery.data.ui.Host || linksQuery.data.effective.Host || '');
    setPort(String(linksQuery.data.ui.Port || linksQuery.data.effective.Port || 443));
  }, [linksQuery.data]);

  const save = async () => {
    setSaving(true);
    setError(null);
    setFields({});
    try {
      await api.put('/api/settings/links', { host: host.trim(), port: Number(port) });
      notifySuccess('Адрес ссылок сохранён');
      await queryClient.invalidateQueries({ queryKey: ['link-settings'] });
    } catch (err) {
      if (err instanceof ApiError) {
        setFields(err.fields ?? {});
        setError(err.message);
      } else {
        setError('Не удалось сохранить адрес');
      }
    } finally {
      setSaving(false);
    }
  };

  const links = linksQuery.data;

  return (
    <Card view="filled" padding="l" className="panel">
      <h2 className="panel__title">Публичный адрес ссылок</h2>
      <p className="hint">Используется в ссылках подключения и QR-кодах. Если поле пустое, адрес определяется автоматически.</p>
      {linksQuery.isLoading && <LoadingBlock text="Загрузка адреса…" />}
      {linksQuery.isError && <ErrorBlock error={linksQuery.error} />}
      {links && (
        <>
          <div className="form">
            <div className="grid-2">
              <Field label="Хост" error={fields.host} hint="Домен или IP без схемы">
                <TextInput value={host} onUpdate={setHost} disabled={!isAdmin} placeholder="vpn.example.com" />
              </Field>
              <Field label="Порт" error={fields.port} hint="Обычно 443">
                <TextInput value={port} onUpdate={setPort} type="number" disabled={!isAdmin} />
              </Field>
            </div>
            {isAdmin && (
              <div className="form__actions">
                <Button view="action" onClick={() => void save()} loading={saving}>
                  Сохранить адрес
                </Button>
              </div>
            )}
            {error && <Alert theme="danger" message={error} />}
          </div>

          <div className="grid-2">
            {(['ui', 'env', 'telemt', 'effective'] as const).map((key) => {
              const item = links[key];
              return (
                <div className="source-card" key={key}>
                  <div className="source-card__head">
                    <SourceBadge source={key === 'effective' ? item.Source || 'auto' : item.Source || key} />
                  </div>
                  <div className="mono">{item.Host || '—'}</div>
                  <div className="hint">порт {item.Port || '—'}</div>
                </div>
              );
            })}
          </div>
          {links.preview && (
            <div className="secret-box">
              <code>{links.preview}</code>
            </div>
          )}
        </>
      )}
    </Card>
  );
}

function PrivacyCard() {
  const { isAdmin } = useAuth();
  const queryClient = useQueryClient();
  const [showIp, setShowIp] = useState(false);
  const [saving, setSaving] = useState(false);

  const privacyQuery = useQuery({
    queryKey: ['privacy-settings'],
    queryFn: () => api.get<{ viewer_show_ip: boolean }>('/api/settings/privacy'),
  });

  useEffect(() => {
    if (privacyQuery.data) setShowIp(privacyQuery.data.viewer_show_ip);
  }, [privacyQuery.data]);

  const save = async (value: boolean) => {
    setShowIp(value);
    setSaving(true);
    try {
      await api.put('/api/settings/privacy', { viewer_show_ip: value });
      notifySuccess('Настройки приватности сохранены');
      await queryClient.invalidateQueries({ queryKey: ['privacy-settings'] });
      await queryClient.invalidateQueries({ queryKey: ['me'] });
    } catch (err) {
      notifyError(err instanceof Error ? err.message : 'Не удалось сохранить настройки');
      setShowIp(!value);
    } finally {
      setSaving(false);
    }
  };

  return (
    <Card view="filled" padding="l" className="panel">
      <h2 className="panel__title">Приватность</h2>
      <div className="switch-row">
        <Switch checked={showIp} onUpdate={(value) => void save(value)} disabled={!isAdmin || saving} content="Показывать IP-адреса наблюдателям" />
      </div>
      <p className="hint">Если выключено, пользователи с ролью «наблюдатель» не видят IP-адреса клиентов.</p>
    </Card>
  );
}
