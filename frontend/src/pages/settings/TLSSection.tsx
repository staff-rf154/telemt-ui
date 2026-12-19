import { useEffect, useRef, useState, type ChangeEvent } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Alert, Button, Card, Label, Select } from '@gravity-ui/uikit';
import { api, ApiError, uploadForm } from '../../api/client';
import type { TLSMode, TLSSettingsResponse, TLSSettingsUpdateResponse } from '../../api/types';
import { useAuth } from '../../auth/AuthContext';
import { Field } from '../../components/Field';
import { LoadingBlock, ErrorBlock } from '../../components/States';
import { formatDateTime } from '../../lib/format';
import { notifySuccess } from '../../lib/toaster';

const modeOptions: Array<{ value: TLSMode; content: string }> = [
  { value: 'none', content: 'Без TLS (HTTP)' },
  { value: 'selfsigned', content: 'Самоподписанный' },
  { value: 'custom', content: 'Свой сертификат' },
];

export function TLSSection() {
  const { isAdmin } = useAuth();
  const queryClient = useQueryClient();
  const certInputRef = useRef<HTMLInputElement>(null);
  const keyInputRef = useRef<HTMLInputElement>(null);
  const [mode, setMode] = useState<TLSMode>('none');
  const [certFile, setCertFile] = useState<File | null>(null);
  const [keyFile, setKeyFile] = useState<File | null>(null);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [uploading, setUploading] = useState(false);

  const tlsQuery = useQuery({
    queryKey: ['tls-settings'],
    queryFn: () => api.get<TLSSettingsResponse>('/api/settings/tls'),
  });

  useEffect(() => {
    if (tlsQuery.data) setMode(tlsQuery.data.mode);
  }, [tlsQuery.data]);

  const reloadAfterRestart = () => {
    window.setTimeout(() => window.location.reload(), 8000);
  };

  const saveMode = async () => {
    setSaving(true);
    setError(null);
    setFields({});
    try {
      await api.put<TLSSettingsUpdateResponse>('/api/settings/tls', { mode });
      notifySuccess('Режим TLS сохранён. Панель перезапустится.');
      await queryClient.invalidateQueries({ queryKey: ['tls-settings'] });
      reloadAfterRestart();
    } catch (err) {
      if (err instanceof ApiError) {
        setFields(err.fields ?? {});
        setError(err.message);
      } else {
        setError('Не удалось сохранить режим TLS');
      }
    } finally {
      setSaving(false);
    }
  };

  const upload = async () => {
    if (!certFile || !keyFile) {
      setError('Выберите файл сертификата и файл ключа');
      return;
    }
    setUploading(true);
    setError(null);
    setFields({});
    try {
      await uploadForm<TLSSettingsUpdateResponse>('/api/settings/tls/upload', { cert: certFile, key: keyFile });
      setCertFile(null);
      setKeyFile(null);
      notifySuccess('Сертификат загружен. Панель перезапустится.');
      await queryClient.invalidateQueries({ queryKey: ['tls-settings'] });
      reloadAfterRestart();
    } catch (err) {
      if (err instanceof ApiError) {
        setFields(err.fields ?? {});
        setError(err.message);
      } else {
        setError('Не удалось загрузить сертификат');
      }
    } finally {
      setUploading(false);
    }
  };

  const onPick = (setter: (file: File | null) => void) => (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0] ?? null;
    event.target.value = '';
    setter(file);
  };

  const data = tlsQuery.data;
  const cert = data?.cert;
  const san = cert ? [...cert.dns_names, ...cert.ip_addresses] : [];

  return (
    <Card view="filled" padding="l" className="panel">
      <div className="panel__head">
        <h2 className="panel__title">Сертификат панели</h2>
        {cert && (
          <Label theme={cert.expired ? 'danger' : cert.self_signed ? 'warning' : 'success'} size="s">
            {cert.expired ? 'Истёк' : cert.self_signed ? 'Самоподписанный' : 'Выдан центром'}
          </Label>
        )}
      </div>
      <p className="hint">
        TLS-сертификат для самого веб-интерфейса. После сохранения панель перезапустится автоматически через несколько секунд.
        Если меняется схема (HTTP ↔ HTTPS), откройте панель по нужному адресу вручную.
      </p>

      {tlsQuery.isLoading && <LoadingBlock text="Загрузка настроек TLS…" />}
      {tlsQuery.isError && <ErrorBlock error={tlsQuery.error} />}

      {data && (
        <>
          <div className="form">
            <Field label="Режим TLS" error={fields.mode} hint="Свой файл или самоподписанный в путь по умолчанию">
              <Select
                value={[mode]}
                onUpdate={(next) => setMode((next[0] as TLSMode) ?? 'none')}
                options={modeOptions}
                disabled={!isAdmin}
                width="max"
              />
            </Field>
            {isAdmin && (
              <div className="form__actions">
                <Button view="action" onClick={() => void saveMode()} loading={saving}>
                  Сохранить режим
                </Button>
              </div>
            )}
            {error && <Alert theme="danger" message={error} />}
          </div>

          <dl className="details details_bordered">
            <div>
              <dt>Источник</dt>
              <dd>{data.source === 'db' ? 'Панель управления' : data.source === 'env' ? 'install.sh / .env' : 'не задан'}</dd>
            </div>
            <div>
              <dt>Сертификат</dt>
              <dd className="mono">{data.cert_path || '—'}</dd>
            </div>
            <div>
              <dt>Ключ</dt>
              <dd className="mono">{data.key_path || '—'}</dd>
            </div>
            {cert && (
              <>
                <div>
                  <dt>Subject</dt>
                  <dd className="mono">{cert.subject}</dd>
                </div>
                <div>
                  <dt>Issuer</dt>
                  <dd className="mono">{cert.issuer}</dd>
                </div>
                <div>
                  <dt>Домены / IP</dt>
                  <dd className="mono">{san.length > 0 ? san.join(', ') : '—'}</dd>
                </div>
                <div>
                  <dt>Действует до</dt>
                  <dd>{formatDateTime(cert.not_after)}</dd>
                </div>
                <div>
                  <dt>Действует с</dt>
                  <dd>{formatDateTime(cert.not_before)}</dd>
                </div>
                <div>
                  <dt>Отпечаток SHA-256</dt>
                  <dd className="mono break-all">{cert.fingerprint_sha256}</dd>
                </div>
              </>
            )}
          </dl>

          {isAdmin && (
            <div className="form">
              <h3 className="panel__subtitle">Свой сертификат</h3>
              <p className="hint">Загрузите PEM-сертификат и приватный ключ. После загрузки режим переключится на «Свой сертификат».</p>
              <input ref={certInputRef} type="file" accept=".pem,.crt,.cer" style={{ display: 'none' }} onChange={onPick(setCertFile)} />
              <input ref={keyInputRef} type="file" accept=".pem,.key" style={{ display: 'none' }} onChange={onPick(setKeyFile)} />
              <div className="row-actions">
                <Button view="outlined" onClick={() => certInputRef.current?.click()}>
                  {certFile ? `Сертификат: ${certFile.name}` : 'Выбрать сертификат'}
                </Button>
                <Button view="outlined" onClick={() => keyInputRef.current?.click()}>
                  {keyFile ? `Ключ: ${keyFile.name}` : 'Выбрать ключ'}
                </Button>
                <Button view="action" onClick={() => void upload()} loading={uploading}>
                  Загрузить и применить
                </Button>
              </div>
              {fields.cert && <Alert theme="danger" message={fields.cert} />}
              {fields.key && <Alert theme="danger" message={fields.key} />}
            </div>
          )}
        </>
      )}
    </Card>
  );
}
