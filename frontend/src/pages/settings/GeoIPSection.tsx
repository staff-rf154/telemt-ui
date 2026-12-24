import { useEffect, useRef, useState, type ChangeEvent } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Alert, Button, Card, Label, TextInput } from '@gravity-ui/uikit';
import { api, ApiError, uploadForm } from '../../api/client';
import type {
  GeoIPCheckResponse,
  GeoIPDatabaseStatus,
  GeoIPStatusResponse,
  GeoIPUpdateSettingsResponse,
  GeoIPUploadResponse,
} from '../../api/types';
import { useAuth } from '../../auth/AuthContext';
import { Field } from '../../components/Field';
import { LoadingBlock, ErrorBlock } from '../../components/States';
import { formatBytes, formatDateTime } from '../../lib/format';
import { notifyError, notifyInfo, notifySuccess } from '../../lib/toaster';

type GeoKind = 'city' | 'asn';

const sourceLabels: Record<string, string> = {
  uploaded: 'загружена вручную',
  auto: 'автообновление sapics',
  env: 'путь из переменной окружения',
  bundled: 'встроена в образ',
  custom: 'нестандартный путь',
};

function formatUpdateInterval(seconds: number): string {
  if (seconds <= 0) return 'выключено';
  if (seconds % 86400 === 0) return `каждые ${seconds / 86400} д`;
  if (seconds % 3600 === 0) return `каждые ${seconds / 3600} ч`;
  if (seconds % 60 === 0) return `каждые ${seconds / 60} мин`;
  return `каждые ${seconds} с`;
}

const kinds: Array<{ id: GeoKind; title: string; file: string; hint: string }> = [
  {
    id: 'city',
    title: 'Город и координаты',
    file: 'GeoLite2-City-IPv4.mmdb + IPv6',
    hint: 'Страна и координаты для карты. Автообновление загружает GeoLite2-City-IPv4.mmdb и GeoLite2-City-IPv6.mmdb из sapics/ip-location-db; вручную можно загрузить combined GeoLite2-City.mmdb.',
  },
  {
    id: 'asn',
    title: 'ASN и оператор',
    file: 'GeoLite2-ASN.mmdb',
    hint: 'Номер автономной системы и название оператора. Файл GeoLite2-ASN.mmdb из sapics/ip-location-db.',
  },
];

export function GeoIPSection() {
  const { isAdmin } = useAuth();
  const queryClient = useQueryClient();
  const cityInputRef = useRef<HTMLInputElement>(null);
  const asnInputRef = useRef<HTMLInputElement>(null);
  const [files, setFiles] = useState<Record<GeoKind, File | null>>({ city: null, asn: null });
  const [uploading, setUploading] = useState<GeoKind | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [fileErrors, setFileErrors] = useState<Record<GeoKind, string | null>>({ city: null, asn: null });
  const [updateSource, setUpdateSource] = useState('');
  const [updateFallback, setUpdateFallback] = useState('');
  const [updateIntervalHours, setUpdateIntervalHours] = useState('24');
  const [updateFields, setUpdateFields] = useState<Record<string, string>>({});
  const [updateTouched, setUpdateTouched] = useState(false);
  const [savingUpdate, setSavingUpdate] = useState(false);
  const [checkingUpdate, setCheckingUpdate] = useState(false);

  const statusQuery = useQuery({
    queryKey: ['geoip-settings'],
    queryFn: () => api.get<GeoIPStatusResponse>('/api/settings/geoip'),
    refetchInterval: 60_000,
  });

  useEffect(() => {
    if (updateTouched) return;
    const upd = statusQuery.data?.update;
    if (!upd) return;
    setUpdateSource(upd.source ?? '');
    setUpdateFallback(upd.fallback_source ?? '');
    const hours = upd.interval_seconds > 0 ? Math.round((upd.interval_seconds / 3600) * 100) / 100 : 0;
    setUpdateIntervalHours(String(hours));
  }, [statusQuery.data?.update, updateTouched]);

  const saveUpdate = async () => {
    setSavingUpdate(true);
    setUpdateFields({});
    try {
      const hours = Number(updateIntervalHours);
      if (!updateIntervalHours.trim() || !Number.isFinite(hours) || hours < 0) {
        setUpdateFields({ interval_seconds: 'Введите неотрицательное число часов' });
        return;
      }
      const result = await api.put<GeoIPUpdateSettingsResponse>('/api/settings/geoip/update', {
        source: updateSource.trim(),
        fallback_source: updateFallback.trim(),
        interval_seconds: Math.round(hours * 3600),
      });
      queryClient.setQueryData(['geoip-settings'], result.settings);
      setUpdateTouched(false);
      notifySuccess('Настройки автообновления GeoIP сохранены');
    } catch (err) {
      if (err instanceof ApiError) {
        setUpdateFields(err.fields ?? {});
        notifyError(err.message);
      } else {
        notifyError('Не удалось сохранить настройки автообновления GeoIP');
      }
    } finally {
      setSavingUpdate(false);
    }
  };

  const checkUpdate = async () => {
    setCheckingUpdate(true);
    try {
      const result = await api.post<GeoIPCheckResponse>('/api/settings/geoip/check');
      queryClient.setQueryData(['geoip-settings'], result.settings);
      if (result.ok) {
        notifySuccess('Проверка обновлений GeoIP завершена');
        await queryClient.invalidateQueries({ queryKey: ['map-points'] });
      } else {
        notifyError(result.error || 'Не удалось проверить обновления GeoIP');
      }
    } catch (err) {
      notifyError(err instanceof Error ? err.message : 'Не удалось проверить обновления GeoIP');
    } finally {
      setCheckingUpdate(false);
    }
  };

  const onPick = (kind: GeoKind) => (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0] ?? null;
    event.target.value = '';
    setFiles((prev) => ({ ...prev, [kind]: file }));
    setFileErrors((prev) => ({ ...prev, [kind]: null }));
  };

  const upload = async (kind: GeoKind) => {
    const file = files[kind];
    if (!file) {
      setFileErrors((prev) => ({ ...prev, [kind]: 'Выберите файл .mmdb' }));
      return;
    }
    setUploading(kind);
    setError(null);
    setFields({});
    setFileErrors((prev) => ({ ...prev, [kind]: null }));
    try {
      const result = await uploadForm<GeoIPUploadResponse>('/api/settings/geoip/upload', { kind, file });
      setFiles((prev) => ({ ...prev, [kind]: null }));
      const label = kind === 'city' ? 'City' : 'ASN';
      notifySuccess(
        result.enriched > 0
          ? `База ${label} загружена и применена. Обогащено IP: ${result.enriched}.`
          : `База ${label} загружена и применена.`,
      );
      if (result.warning) {
        notifyInfo(result.warning);
      }
      queryClient.setQueryData(['geoip-settings'], result.settings);
      await queryClient.invalidateQueries({ queryKey: ['map-points'] });
    } catch (err) {
      if (err instanceof ApiError) {
        setFields(err.fields ?? {});
        if (err.fields?.file) {
          setFileErrors((prev) => ({ ...prev, [kind]: err.fields?.file ?? null }));
        } else {
          setError(err.message);
        }
      } else {
        setError('Не удалось загрузить базу GeoIP');
      }
    } finally {
      setUploading(null);
    }
  };

  const renderCard = (kind: GeoKind, inputRef: React.RefObject<HTMLInputElement | null>) => {
    const meta = kinds.find((item) => item.id === kind)!;
    const db: GeoIPDatabaseStatus | undefined =
      kind === 'city' ? statusQuery.data?.city : statusQuery.data?.asn;
    const file = files[kind];
    return (
      <div className="geoip-card" key={kind}>
        <div className="geoip-card__head">
          <h3 className="geoip-card__title">{meta.title}</h3>
          <Label theme={db?.loaded ? 'success' : 'warning'} size="s">
            {db?.loaded ? 'загружена' : 'не загружена'}
          </Label>
        </div>
        <p className="hint">{meta.hint}</p>
        <dl className="details geoip-card__details">
          <div>
            <dt>Файл</dt>
            <dd className="mono">{meta.file}</dd>
          </div>
          <div>
            <dt>Тип базы</dt>
            <dd>{db?.database_type || '—'}</dd>
          </div>
          <div>
            <dt>Источник</dt>
            <dd>{db?.source ? sourceLabels[db.source] ?? db.source : '—'}</dd>
          </div>
          <div>
            <dt>Размер</dt>
            <dd>{db?.loaded ? formatBytes(db.size) : '—'}</dd>
          </div>
          <div>
            <dt>Обновлён</dt>
            <dd>{formatDateTime(db?.updated_at)}</dd>
          </div>
          <div className="geoip-card__path">
            <dt>Путь</dt>
            <dd className="mono break-all">{db?.path || '—'}</dd>
          </div>
        </dl>
        <input
          ref={inputRef}
          type="file"
          accept=".mmdb"
          style={{ display: 'none' }}
          onChange={onPick(kind)}
        />
        <div className="row-actions">
          <Button view="outlined" onClick={() => inputRef.current?.click()} disabled={uploading !== null}>
            {file ? `Выбран: ${file.name}` : 'Выбрать .mmdb'}
          </Button>
          <Button
            view="action"
            onClick={() => void upload(kind)}
            loading={uploading === kind}
            disabled={uploading !== null && uploading !== kind}
          >
            Загрузить и применить
          </Button>
        </div>
        {fileErrors[kind] && <Alert theme="danger" message={fileErrors[kind] ?? ''} />}
      </div>
    );
  };

  return (
    <Card view="filled" padding="l" className="panel">
      <div className="panel__head">
        <h2 className="panel__title">Базы GeoIP</h2>
        {statusQuery.data && (
          <Label theme={statusQuery.data.available ? 'success' : 'warning'} size="s">
            {statusQuery.data.available ? 'GeoIP активен' : 'GeoIP не подключён'}
          </Label>
        )}
      </div>
      <p className="hint">
        В образ встроены базовые City (IPv4/IPv6) и ASN; фоновый updater периодически проверяет
        sapics/ip-location-db и заменяет их без перезапуска. Ручная загрузка combined
        GeoLite2-City.mmdb имеет приоритет над автообновлением. База City нужна для координат на карте,
        база ASN — для номера и названия оператора.
      </p>

      {statusQuery.isLoading && <LoadingBlock text="Загрузка статуса GeoIP…" />}
      {statusQuery.isError && <ErrorBlock error={statusQuery.error} onRetry={() => void statusQuery.refetch()} />}
      {error && <Alert theme="danger" message={error} />}
      {fields.kind && <Alert theme="danger" message={fields.kind} />}

      {statusQuery.data && (
        <>
          <div className="geoip-grid">
            {renderCard('city', cityInputRef)}
            {renderCard('asn', asnInputRef)}
          </div>
          {statusQuery.data.update && (
            <div className="geoip-update">
              <div className="geoip-update__head">
                <h3 className="geoip-card__title">Автообновление</h3>
                <Label theme={statusQuery.data.update.enabled ? (statusQuery.data.update.last_error ? 'warning' : 'success') : 'normal'} size="s">
                  {statusQuery.data.update.enabled ? (statusQuery.data.update.last_error ? 'ошибка' : 'включено') : 'выключено'}
                </Label>
              </div>
              <p className="hint">
                Проверка обновлений: {formatUpdateInterval(statusQuery.data.update.interval_seconds)}. Источник:{' '}
                <span className="mono break-all">{statusQuery.data.update.source || '—'}</span>
                {statusQuery.data.update.fallback_source && (
                  <>
                    {' '}· резервный:{' '}
                    <span className="mono break-all">{statusQuery.data.update.fallback_source}</span>
                  </>
                )}
              </p>
              <dl className="details geoip-card__details">
                <div>
                  <dt>Последняя проверка</dt>
                  <dd>{formatDateTime(statusQuery.data.update.last_checked)}</dd>
                </div>
                <div>
                  <dt>Последнее применение</dt>
                  <dd>{formatDateTime(statusQuery.data.update.last_success)}</dd>
                </div>
                <div>
                  <dt>Версия City</dt>
                  <dd className="mono">{statusQuery.data.update.city_version || '—'}</dd>
                </div>
                <div>
                  <dt>Версия ASN</dt>
                  <dd className="mono">{statusQuery.data.update.asn_version || '—'}</dd>
                </div>
              </dl>
              {statusQuery.data.update.last_error && (
                <Alert theme="warning" title="Последняя проверка не удалась" message={statusQuery.data.update.last_error} />
              )}
              {isAdmin && (
                <div className="form geoip-update__form">
                  <Field
                    label="Источник обновления"
                    error={updateFields.source}
                    hint="Базовый URL с файлами geolite2-city-ipv4.mmdb, geolite2-city-ipv6.mmdb и geolite2-asn.mmdb (формат sapics/ip-location-db)."
                  >
                    <TextInput
                      value={updateSource}
                      onUpdate={(value) => {
                        setUpdateSource(value);
                        setUpdateTouched(true);
                      }}
                      disabled={savingUpdate || checkingUpdate}
                    />
                  </Field>
                  <Field
                    label="Резервный источник"
                    error={updateFields.fallback_source}
                    hint="Необязательно. Используется, если основной источник недоступен."
                  >
                    <TextInput
                      value={updateFallback}
                      onUpdate={(value) => {
                        setUpdateFallback(value);
                        setUpdateTouched(true);
                      }}
                      disabled={savingUpdate || checkingUpdate}
                    />
                  </Field>
                  <Field
                    label="Расписание, часов"
                    error={updateFields.interval_seconds}
                    hint="0 — выключить автообновление. Например, 24 — раз в сутки."
                  >
                    <TextInput
                      value={updateIntervalHours}
                      onUpdate={(value) => {
                        setUpdateIntervalHours(value);
                        setUpdateTouched(true);
                      }}
                      type="number"
                      disabled={savingUpdate || checkingUpdate}
                    />
                  </Field>
                  <div className="form__actions">
                    <Button view="action" onClick={() => void saveUpdate()} loading={savingUpdate} disabled={checkingUpdate}>
                      Сохранить
                    </Button>
                    <Button view="outlined" onClick={() => void checkUpdate()} loading={checkingUpdate} disabled={savingUpdate}>
                      Проверить сейчас
                    </Button>
                  </div>
                </div>
              )}
            </div>
          )}
        </>
      )}
    </Card>
  );
}
