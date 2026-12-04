import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Alert, Button, Card, Label, Text, TextInput } from '@gravity-ui/uikit';
import { useAuth } from '../auth/AuthContext';
import { api, ApiError } from '../api/client';
import type { TelemtStatus } from '../api/types';
import { Field } from '../components/Field';
import { notifySuccess } from '../lib/toaster';

type CheckResult = {
  connected: boolean;
  version?: string;
  error?: string;
  capabilities?: TelemtStatus['capabilities'];
};

export function OnboardingPage() {
  const { me, refresh } = useAuth();
  const navigate = useNavigate();
  const [apiUrl, setApiUrl] = useState('http://telemt:9091');
  const [token, setToken] = useState('');
  const [tokenSet, setTokenSet] = useState(false);
  const [check, setCheck] = useState<CheckResult | null>(null);
  const [checking, setChecking] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    api
      .get<TelemtStatus>('/api/settings/telemt')
      .then((status) => {
        if (!active) return;
        if (status.api_url) setApiUrl(status.api_url);
        setTokenSet(status.token_set);
        if (status.connected) {
          setCheck({ connected: true, version: status.version, capabilities: status.capabilities });
        }
      })
      .catch(() => undefined);
    return () => {
      active = false;
    };
  }, []);

  const runCheck = async () => {
    setChecking(true);
    setError(null);
    try {
      const result = await api.post<CheckResult>('/api/settings/telemt/check', { api_url: apiUrl, token });
      setCheck(result);
      if (!result.connected) {
        setError(result.error || 'Не удалось подключиться к Control API');
      }
    } catch (err) {
      setError(err instanceof ApiError ? err.fields?.api_url ?? err.message : 'Не удалось проверить соединение');
    } finally {
      setChecking(false);
    }
  };

  const save = async () => {
    setSaving(true);
    setError(null);
    try {
      await api.put<TelemtStatus>('/api/settings/telemt', { api_url: apiUrl, token });
      await refresh();
      notifySuccess('Подключение к telemt сохранено', 'Готово');
      navigate('/', { replace: true });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Не удалось сохранить подключение');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="onboarding-page">
      <Card view="filled" padding="xl" className="onboarding-card">
        <div className="onboarding-card__head">
          <div>
            <Text variant="header-2" as="h1">
              Подключение к telemt
            </Text>
            <Text variant="body-1" color="secondary">
              Укажите адрес Control API и токен. Токен шифруется ключом TELEMT_UI_SECRET_KEY.
            </Text>
          </div>
          <Label theme={me?.telemt_configured ? 'success' : 'warning'} size="s">
            {me?.telemt_configured ? 'Настроено' : 'Требуется настройка'}
          </Label>
        </div>

        <div className="form">
          <Field label="Адрес Control API" hint="Например, http://telemt:9091 или https://127.0.0.1:9091">
            <TextInput size="l" value={apiUrl} onUpdate={setApiUrl} placeholder="http://telemt:9091" />
          </Field>
          <Field
            label="Токен Control API"
            hint={tokenSet ? 'Токен уже сохранён. Оставьте поле пустым, чтобы не менять его.' : 'Значение из TELEMT_API_TOKEN или secret-файла telemt'}
          >
            <TextInput size="l" type="password" value={token} onUpdate={setToken} autoComplete="off" placeholder={tokenSet ? '••••••••' : ''} />
          </Field>

          <div className="form__actions">
            <Button view="outlined" size="l" onClick={() => void runCheck()} loading={checking}>
              Проверить соединение
            </Button>
            <Button view="action" size="l" onClick={() => void save()} loading={saving}>
              Сохранить и продолжить
            </Button>
          </div>

          {error && <Alert theme="danger" title="Не удалось подключиться" message={error} />}

          {check?.connected && (
            <Alert
              theme="success"
              title={`Соединение установлено${check.version ? `, telemt ${check.version}` : ''}`}
              message={
                <div className="capabilities">
                  <div>API: {check.capabilities?.api_version ?? '—'}</div>
                  <div>Схема конфигурации: {check.capabilities?.config_schema ?? '—'}</div>
                  <div>Доступно операций: {check.capabilities?.operations.filter((op) => op.available).length ?? 0}</div>
                </div>
              }
            />
          )}
        </div>

        <Text variant="caption-2" color="secondary">
          Если telemt недоступен, проверьте whitelist Control API, сеть контейнеров и токен. Изменения можно повторить позже в
          «Настройки → Подключение».
        </Text>
      </Card>
    </div>
  );
}
