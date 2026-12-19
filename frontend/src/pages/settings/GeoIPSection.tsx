import { useRef, useState, type ChangeEvent } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Alert, Button, Card, Label } from '@gravity-ui/uikit';
import { api, ApiError, uploadForm } from '../../api/client';
import type { GeoIPDatabaseStatus, GeoIPStatusResponse, GeoIPUploadResponse } from '../../api/types';
import { LoadingBlock, ErrorBlock } from '../../components/States';
import { formatBytes, formatDateTime } from '../../lib/format';
import { notifyInfo, notifySuccess } from '../../lib/toaster';

type GeoKind = 'city' | 'asn';

const kinds: Array<{ id: GeoKind; title: string; file: string; hint: string }> = [
  {
    id: 'city',
    title: 'Город и координаты',
    file: 'GeoLite2-City.mmdb',
    hint: 'Страна, название и координаты для карты. Файл GeoLite2-City.mmdb из MaxMind.',
  },
  {
    id: 'asn',
    title: 'ASN и оператор',
    file: 'GeoLite2-ASN.mmdb',
    hint: 'Номер автономной системы и название оператора. Файл GeoLite2-ASN.mmdb из MaxMind.',
  },
];

export function GeoIPSection() {
  const queryClient = useQueryClient();
  const cityInputRef = useRef<HTMLInputElement>(null);
  const asnInputRef = useRef<HTMLInputElement>(null);
  const [files, setFiles] = useState<Record<GeoKind, File | null>>({ city: null, asn: null });
  const [uploading, setUploading] = useState<GeoKind | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [fileErrors, setFileErrors] = useState<Record<GeoKind, string | null>>({ city: null, asn: null });

  const statusQuery = useQuery({
    queryKey: ['geoip-settings'],
    queryFn: () => api.get<GeoIPStatusResponse>('/api/settings/geoip'),
  });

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
        Загрузите mmdb-базы MaxMind GeoLite2. Файлы сохраняются в каталоге данных панели и применяются сразу,
        без перезапуска: новые подключения и уже накопленные IP обогащаются автоматически. База City нужна для
        координат на карте, база ASN — для номера и названия оператора.
      </p>

      {statusQuery.isLoading && <LoadingBlock text="Загрузка статуса GeoIP…" />}
      {statusQuery.isError && <ErrorBlock error={statusQuery.error} onRetry={() => void statusQuery.refetch()} />}
      {error && <Alert theme="danger" message={error} />}
      {fields.kind && <Alert theme="danger" message={fields.kind} />}

      {statusQuery.data && (
        <div className="geoip-grid">
          {renderCard('city', cityInputRef)}
          {renderCard('asn', asnInputRef)}
        </div>
      )}
    </Card>
  );
}
