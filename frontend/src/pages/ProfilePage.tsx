import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Alert, Button, Card, Label, Select, TextInput } from '@gravity-ui/uikit';
import { api, ApiError } from '../api/client';
import type { SessionInfo, TOTPSetupResponse } from '../api/types';
import { useAuth } from '../auth/AuthContext';
import { useThemeMode, type ThemeMode } from '../theme/ThemeContext';
import { PageHeader } from '../components/PageHeader';
import { Field } from '../components/Field';
import { DataTable, type Column } from '../components/DataTable';
import { EmptyBlock, ErrorBlock, LoadingBlock } from '../components/States';
import { QrCard } from '../components/QrCard';
import { CopyButton } from '../components/CopyButton';
import { formatDateTime } from '../lib/format';
import { notifySuccess } from '../lib/toaster';

const themeOptions: Array<{ value: ThemeMode; label: string }> = [
  { value: 'light', label: 'Светлая' },
  { value: 'dark', label: 'Тёмная' },
  { value: 'light-hc', label: 'Светлая контрастная' },
  { value: 'dark-hc', label: 'Тёмная контрастная' },
  { value: 'system', label: 'Как в системе' },
];

export function ProfilePage() {
  const { me, logout } = useAuth();
  const { mode, setMode } = useThemeMode();

  return (
    <div className="page">
      <PageHeader title="Профиль" description="Учётная запись, пароль, двухфакторная аутентификация и оформление." crumbs={[{ label: 'Главная' }, { label: 'Профиль' }]} />

      <div className="grid-2">
        <Card view="filled" padding="l" className="panel">
          <h2 className="panel__title">Учётная запись</h2>
          {me && (
            <dl className="details">
              <div>
                <dt>Имя</dt>
                <dd>{me.user.username}</dd>
              </div>
              <div>
                <dt>Роль</dt>
                <dd>{me.user.role === 'admin' ? 'Администратор' : 'Наблюдатель'}</dd>
              </div>
              <div>
                <dt>Создана</dt>
                <dd>{formatDateTime(me.user.created_at)}</dd>
              </div>
              <div>
                <dt>Последний вход</dt>
                <dd>{formatDateTime(me.user.last_login_at)}</dd>
              </div>
              <div>
                <dt>Последний IP</dt>
                <dd>{me.user.last_ip || '—'}</dd>
              </div>
              <div>
                <dt>2FA</dt>
                <dd>{me.totp_enabled ? <Label theme="success" size="s">включена</Label> : <Label theme="unknown" size="s">выключена</Label>}</dd>
              </div>
            </dl>
          )}
          <div className="form__actions">
            <Button view="outlined" onClick={() => void logout()}>
              Выйти
            </Button>
          </div>
        </Card>

        <Card view="filled" padding="l" className="panel">
          <h2 className="panel__title">Оформление</h2>
          <Field label="Тема интерфейса" hint="Выбор сохраняется в этом браузере">
            <Select
              value={[mode]}
              onUpdate={(value) => setMode((value[0] as ThemeMode) ?? 'light')}
              options={themeOptions.map((option) => ({ value: option.value, content: option.label }))}
            />
          </Field>
          <VersionCard />
        </Card>
      </div>

      <div className="grid-2">
        <ChangePasswordCard />
        <TwoFactorCard />
      </div>

      <ActiveSessionsCard />
    </div>
  );
}

function ActiveSessionsCard() {
  const sessionsQuery = useQuery({
    queryKey: ['my-sessions'],
    queryFn: () => api.get<{ sessions: SessionInfo[] | null }>('/api/auth/sessions'),
  });
  const sessions = sessionsQuery.data?.sessions ?? [];

  const columns: Column<SessionInfo>[] = [
    {
      key: 'ip',
      title: 'IP',
      render: (row) => (
        <span>
          {row.ip || '—'} {row.current && <Label theme="info" size="s">текущая</Label>}
        </span>
      ),
    },
    { key: 'user_agent', title: 'Устройство', hideOnMobile: true, render: (row) => row.user_agent || '—' },
    { key: 'last_seen', title: 'Активность', hideOnMobile: true, render: (row) => formatDateTime(row.last_seen_at ?? row.created_at) },
    { key: 'expires', title: 'Истекает', hideOnMobile: true, render: (row) => formatDateTime(row.expires_at) },
  ];

  return (
    <Card view="filled" padding="l" className="panel">
      <div className="panel__head">
        <h2 className="panel__title">Активные сессии</h2>
      </div>
      <p className="hint">Сессии с вашей учётной записью. Если видите незнакомую, смените пароль — остальные сессии завершатся.</p>
      {sessionsQuery.isLoading && <LoadingBlock text="Загрузка сессий…" />}
      {sessionsQuery.isError && <ErrorBlock error={sessionsQuery.error} onRetry={() => void sessionsQuery.refetch()} />}
      {sessionsQuery.data && (
        <DataTable
          columns={columns}
          rows={sessions}
          rowKey={(row) => row.id}
          caption="Ваши активные сессии"
          empty={<EmptyBlock title="Активных сессий нет" />}
        />
      )}
    </Card>
  );
}

function VersionCard() {
  const versionQuery = useQuery({
    queryKey: ['version'],
    queryFn: () => api.get<{ version: string }>('/api/version'),
  });
  const statusQuery = useQuery({
    queryKey: ['telemt-status'],
    queryFn: () => api.get<{ telemt: { version?: string; connected: boolean } }>('/api/telemt/status'),
  });
  return (
    <dl className="details details_bordered">
      <div>
        <dt>Версия панели</dt>
        <dd>{versionQuery.data?.version ?? '—'}</dd>
      </div>
      <div>
        <dt>Версия telemt</dt>
        <dd>{statusQuery.data?.telemt.version ?? (statusQuery.data?.telemt.connected ? '—' : 'нет связи')}</dd>
      </div>
    </dl>
  );
}

function ChangePasswordCard() {
  const [current, setCurrent] = useState('');
  const [next, setNext] = useState('');
  const [repeat, setRepeat] = useState('');
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const save = async () => {
    setError(null);
    setFields({});
    if (next !== repeat) {
      setFields({ repeat: 'Пароли не совпадают' });
      return;
    }
    setSaving(true);
    try {
      await api.post('/api/auth/password', { current_password: current, new_password: next });
      notifySuccess('Пароль изменён. Остальные сессии завершены.');
      setCurrent('');
      setNext('');
      setRepeat('');
    } catch (err) {
      if (err instanceof ApiError) {
        setFields(err.fields ?? {});
        setError(err.message);
      } else {
        setError('Не удалось изменить пароль');
      }
    } finally {
      setSaving(false);
    }
  };

  return (
    <Card view="filled" padding="l" className="panel">
      <h2 className="panel__title">Смена пароля</h2>
      <div className="form">
        <Field label="Текущий пароль">
          <TextInput value={current} onUpdate={setCurrent} type="password" />
        </Field>
        <Field label="Новый пароль" error={fields.new_password} hint="Минимум 12 символов">
          <TextInput value={next} onUpdate={setNext} type="password" />
        </Field>
        <Field label="Повторите новый пароль" error={fields.repeat}>
          <TextInput value={repeat} onUpdate={setRepeat} type="password" />
        </Field>
        {error && <Alert theme="danger" message={error} />}
        <div className="form__actions">
          <Button view="action" onClick={() => void save()} loading={saving} disabled={!current || !next}>
            Изменить пароль
          </Button>
        </div>
      </div>
    </Card>
  );
}

function TwoFactorCard() {
  const queryClient = useQueryClient();
  const [setup, setSetup] = useState<TOTPSetupResponse | null>(null);
  const [code, setCode] = useState('');
  const [password, setPassword] = useState('');
  const [disableMode, setDisableMode] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const statusQuery = useQuery({
    queryKey: ['totp-status'],
    queryFn: () => api.get<{ enabled: boolean; confirmed_at?: string }>('/api/auth/totp'),
  });

  const startSetup = async () => {
    setBusy(true);
    setError(null);
    try {
      const result = await api.post<TOTPSetupResponse>('/api/auth/totp/setup');
      setSetup(result);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Не удалось начать настройку 2FA');
    } finally {
      setBusy(false);
    }
  };

  const enable = async () => {
    setBusy(true);
    setError(null);
    try {
      await api.post('/api/auth/totp/enable', { code });
      notifySuccess('Двухфакторная аутентификация включена');
      setSetup(null);
      setCode('');
      await queryClient.invalidateQueries({ queryKey: ['totp-status'] });
      await queryClient.invalidateQueries({ queryKey: ['me'] });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Неверный код');
    } finally {
      setBusy(false);
    }
  };

  const disable = async () => {
    setBusy(true);
    setError(null);
    try {
      await api.post('/api/auth/totp/disable', { password });
      notifySuccess('Двухфакторная аутентификация отключена');
      setDisableMode(false);
      setPassword('');
      await queryClient.invalidateQueries({ queryKey: ['totp-status'] });
      await queryClient.invalidateQueries({ queryKey: ['me'] });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Не удалось отключить 2FA');
    } finally {
      setBusy(false);
    }
  };

  const enabled = statusQuery.data?.enabled ?? false;

  return (
    <Card view="filled" padding="l" className="panel">
      <div className="panel__head">
        <h2 className="panel__title">Двухфакторная аутентификация</h2>
        {enabled ? <Label theme="success" size="s">включена</Label> : <Label theme="unknown" size="s">выключена</Label>}
      </div>

      {statusQuery.isLoading && <p className="hint">Проверка статуса…</p>}
      {error && <Alert theme="danger" message={error} />}

      {!enabled && !setup && (
        <>
          <p className="hint">Добавьте второй фактор через приложение-аутентификатор (TOTP).</p>
          <Button view="action" onClick={() => void startSetup()} loading={busy}>
            Настроить 2FA
          </Button>
        </>
      )}

      {setup && (
        <div className="stack">
          <p className="hint">Отсканируйте QR-код или введите секрет вручную, затем подтвердите кодом из приложения.</p>
          <QrCard link={setup.otpauth_url} size={180} />
          <div className="secret-box">
            <code>{setup.secret}</code>
            <CopyButton text={setup.secret} label="Скопировать секрет" size="s" />
          </div>
          <div className="field">
            <div className="field__label">Резервные коды</div>
            <p className="hint">Сохраните их в надёжном месте. Каждый код одноразовый.</p>
            <div className="recovery-codes">
              {setup.recovery_codes.map((item) => (
                <code key={item}>{item}</code>
              ))}
            </div>
            <CopyButton text={setup.recovery_codes.join('\n')} label="Скопировать все коды" size="s" />
          </div>
          <Field label="Код из приложения">
            <TextInput value={code} onUpdate={setCode} placeholder="000000" />
          </Field>
          <div className="form__actions">
            <Button view="action" onClick={() => void enable()} loading={busy} disabled={code.trim().length < 6}>
              Включить 2FA
            </Button>
            <Button view="flat" onClick={() => setSetup(null)}>
              Отмена
            </Button>
          </div>
        </div>
      )}

      {enabled && !disableMode && (
        <div className="form__actions">
          <Button view="outlined" onClick={() => setDisableMode(true)}>
            Отключить 2FA
          </Button>
        </div>
      )}

      {enabled && disableMode && (
        <div className="form">
          <Field label="Подтвердите паролем" hint="Для отключения защиты">
            <TextInput value={password} onUpdate={setPassword} type="password" />
          </Field>
          <div className="form__actions">
            <Button view="outlined" onClick={() => void disable()} loading={busy} disabled={!password}>
              Отключить
            </Button>
            <Button view="flat" onClick={() => setDisableMode(false)}>
              Отмена
            </Button>
          </div>
        </div>
      )}
    </Card>
  );
}
