import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Button, Card, Select, TextInput } from '@gravity-ui/uikit';
import { api } from '../api/client';
import type { CollectorStatus, CountryCount, MapPoint, TelemetrySeriesPoint, TelemetrySummary } from '../api/types';
import { PageHeader } from '../components/PageHeader';
import { KpiTile } from '../components/KpiTile';
import { LoadingBlock, ErrorBlock, EmptyBlock } from '../components/States';
import { DataTable, type Column } from '../components/DataTable';
import { countryFlag, formatBytes, formatDateTime, formatNumber } from '../lib/format';

export function TelemetryPage() {
  const [days, setDays] = useState('30');
  const [search, setSearch] = useState('');

  const summaryQuery = useQuery({
    queryKey: ['telemetry-summary'],
    queryFn: () => api.get<TelemetrySummary>('/api/telemetry/summary'),
    refetchInterval: 60_000,
  });
  const countriesQuery = useQuery({
    queryKey: ['telemetry-countries'],
    queryFn: () => api.get<{ countries: CountryCount[] | null }>('/api/telemetry/countries'),
    refetchInterval: 60_000,
  });
  const seriesQuery = useQuery({
    queryKey: ['telemetry-series', days],
    queryFn: () => api.get<{ series: TelemetrySeriesPoint[] | null }>(`/api/telemetry/timeseries?days=${days}`),
  });
  const mapQuery = useQuery({
    queryKey: ['telemetry-map'],
    queryFn: () => api.get<{ points: MapPoint[] | null }>('/api/telemetry/map'),
    refetchInterval: 60_000,
  });
  const collectorQuery = useQuery({
    queryKey: ['telemetry-collector'],
    queryFn: () => api.get<{ collector?: CollectorStatus; last_success_at?: string; last_error?: string; geo_available?: boolean; geo_build_time?: string }>(
      '/api/telemetry/collector',
    ),
    refetchInterval: 60_000,
  });

  const summary = summaryQuery.data;
  const countries = countriesQuery.data?.countries ?? [];
  const series = seriesQuery.data?.series ?? [];
  const points = mapQuery.data?.points ?? [];
  const filteredPoints = useMemo(() => {
    const term = search.trim().toLowerCase();
    if (!term) return points;
    return points.filter(
      (point) =>
        point.username.toLowerCase().includes(term) ||
        point.country_name.toLowerCase().includes(term) ||
        (point.ip ?? '').includes(term) ||
        point.operator.toLowerCase().includes(term),
    );
  }, [points, search]);

  const totalCountry = countries.reduce((sum, item) => sum + item.Count, 0);

  const countryColumns: Column<CountryCount>[] = [
    { key: 'country', title: 'Страна', render: (row) => `${countryFlag(row.CountryCode)} ${row.CountryName || row.CountryCode}` },
    { key: 'count', title: 'Клиентов', align: 'right', render: (row) => formatNumber(row.Count) },
    {
      key: 'share',
      title: 'Доля',
      render: (row) => (
        <div className="share">
          <div className="share__bar" style={{ width: `${totalCountry > 0 ? Math.max(2, (row.Count / totalCountry) * 100) : 0}%` }} />
          <span>{totalCountry > 0 ? `${Math.round((row.Count / totalCountry) * 100)}%` : '—'}</span>
        </div>
      ),
    },
  ];

  const pointColumns: Column<MapPoint>[] = [
    { key: 'username', title: 'Клиент', render: (row) => row.username },
    { key: 'geo', title: 'Страна', render: (row) => `${countryFlag(row.country_code)} ${row.country_name || row.country_code}` },
    { key: 'operator', title: 'Оператор', hideOnMobile: true, render: (row) => row.operator || '—' },
    { key: 'ip', title: 'IP', hideOnMobile: true, render: (row) => (row.ip ? <span className="mono">{row.ip}</span> : '—') },
    { key: 'seen', title: 'Активность', render: (row) => formatDateTime(row.last_seen) },
  ];

  return (
    <div className="page">
      <PageHeader
        title="Телеметрия"
        description="География, трафик и активность клиентов по данным сборщика."
        crumbs={[{ label: 'Главная' }, { label: 'Телеметрия' }]}
        actions={
          <Button view="outlined" onClick={() => void summaryQuery.refetch()} loading={summaryQuery.isFetching}>
            Обновить
          </Button>
        }
      />

      {summaryQuery.isLoading && <LoadingBlock text="Загрузка телеметрии…" />}
      {summaryQuery.isError && <ErrorBlock error={summaryQuery.error} onRetry={() => void summaryQuery.refetch()} />}

      {summary && (
        <section className="kpi-grid" aria-label="Показатели телеметрии">
          <KpiTile label="Клиентов" value={formatNumber(summary.clients_total)} hint={`${formatNumber(summary.clients_enabled)} активных`} />
          <KpiTile label="Стран" value={formatNumber(summary.countries)} hint={`${formatNumber(summary.foreign_clients)} иностранных подключений`} />
          <KpiTile label="Новые страны 24ч" value={formatNumber(summary.new_countries_24h)} tone={summary.new_countries_24h > 0 ? 'warning' : 'success'} />
          <KpiTile label="Трафик всего" value={formatBytes(summary.traffic_total)} hint={`↑ ${formatBytes(summary.traffic_in)} · ↓ ${formatBytes(summary.traffic_out)}`} />
          <KpiTile label="События риска" value={formatNumber(summary.risk_events)} tone={summary.risk_events > 0 ? 'danger' : 'success'} />
          <KpiTile
            label="Сборщик"
            value={summary.collector?.running ? 'Работает' : 'Остановлен'}
            tone={summary.collector?.running ? 'success' : 'warning'}
            hint={summary.collector?.last_success_at ? formatDateTime(summary.collector.last_success_at) : 'Нет данных'}
          />
        </section>
      )}

      <div className="grid-2">
        <Card view="filled" padding="l" className="panel">
          <div className="panel__head">
            <h2 className="panel__title">Динамика трафика</h2>
            <Select
              value={[days]}
              onUpdate={(value) => setDays(value[0] ?? '30')}
              options={[
                { value: '7', content: '7 дней' },
                { value: '30', content: '30 дней' },
                { value: '90', content: '90 дней' },
                { value: '365', content: 'Год' },
              ]}
              width="auto"
            />
          </div>
          {seriesQuery.isLoading && <LoadingBlock text="Загрузка динамики…" />}
          {seriesQuery.isError && <ErrorBlock error={seriesQuery.error} />}
          {!seriesQuery.isLoading && series.length === 0 && <EmptyBlock title="Нет данных за период" description="Сборщик ещё не накопил статистику." />}
          {series.length > 0 && <SeriesChart series={series} />}
        </Card>

        <Card view="filled" padding="l" className="panel">
          <h2 className="panel__title">Сборщик и геоданные</h2>
          {collectorQuery.isLoading && <LoadingBlock text="Загрузка статуса…" />}
          {collectorQuery.data && (
            <dl className="details">
              <div>
                <dt>Состояние</dt>
                <dd>{collectorQuery.data.collector?.running ? 'Работает' : 'Остановлен'}</dd>
              </div>
              <div>
                <dt>Последний успех</dt>
                <dd>{formatDateTime(collectorQuery.data.collector?.last_success_at ?? collectorQuery.data.last_success_at)}</dd>
              </div>
              <div>
                <dt>Последняя ошибка</dt>
                <dd>{collectorQuery.data.collector?.last_error || collectorQuery.data.last_error || 'Нет'}</dd>
              </div>
              <div>
                <dt>Геобаза</dt>
                <dd>{collectorQuery.data.geo_available ? `Доступна${collectorQuery.data.geo_build_time ? ` (${collectorQuery.data.geo_build_time})` : ''}` : 'Недоступна'}</dd>
              </div>
            </dl>
          )}
        </Card>
      </div>

      <Card view="filled" padding="l" className="panel">
        <h2 className="panel__title">Карта подключений</h2>
        {mapQuery.isLoading && <LoadingBlock text="Загрузка карты…" />}
        {mapQuery.isError && <ErrorBlock error={mapQuery.error} />}
        {points.length === 0 && !mapQuery.isLoading && <EmptyBlock title="Точек пока нет" description="Геоданные появятся после подключений клиентов." />}
        {points.length > 0 && (
          <>
            <WorldMap points={points} />
            <p className="hint">Схематичная карта по координатам последних подключений. Наведите на точку, чтобы увидеть клиента.</p>
          </>
        )}
      </Card>

      <div className="grid-2">
        <Card view="filled" padding="l" className="panel">
          <h2 className="panel__title">Страны</h2>
          {countries.length === 0 ? (
            <EmptyBlock title="Стран пока нет" />
          ) : (
            <DataTable columns={countryColumns} rows={countries} rowKey={(row) => row.CountryCode} caption="Распределение по странам" />
          )}
        </Card>
        <Card view="filled" padding="l" className="panel">
          <div className="panel__head">
            <h2 className="panel__title">Подключения</h2>
            <TextInput value={search} onUpdate={setSearch} placeholder="Поиск по клиенту, стране, IP" hasClear />
          </div>
          {filteredPoints.length === 0 ? (
            <EmptyBlock title="Ничего не найдено" />
          ) : (
            <DataTable columns={pointColumns} rows={filteredPoints.slice(0, 200)} rowKey={(row) => `${row.client_id}-${row.ip ?? row.country_code}-${row.last_seen}`} caption="Последние подключения" />
          )}
        </Card>
      </div>
    </div>
  );
}

function SeriesChart({ series }: { series: TelemetrySeriesPoint[] }) {
  const max = series.reduce((value, point) => Math.max(value, point.bytes_in + point.bytes_out), 0);
  return (
    <div className="series" role="img" aria-label="Столбчатая диаграмма трафика">
      {series.map((point) => {
        const total = point.bytes_in + point.bytes_out;
        const height = max > 0 ? Math.max(3, Math.round((total / max) * 160)) : 3;
        return (
          <div key={point.day} className="series__item" title={`${point.day}: ↑ ${formatBytes(point.bytes_in)} · ↓ ${formatBytes(point.bytes_out)}`}>
            <div className="series__bar" style={{ height }} />
            <span className="series__label">{point.day.slice(5)}</span>
          </div>
        );
      })}
    </div>
  );
}

function WorldMap({ points }: { points: MapPoint[] }) {
  const width = 720;
  const height = 360;
  const projected = points
    .filter((point) => typeof point.latitude === 'number' && typeof point.longitude === 'number')
    .map((point) => ({
      ...point,
      x: ((point.longitude! + 180) / 360) * width,
      y: ((90 - point.latitude!) / 180) * height,
    }));

  return (
    <div className="world-map">
      <svg viewBox={`0 0 ${width} ${height}`} role="img" aria-label="Карта точек подключений">
        <rect x={0} y={0} width={width} height={height} rx={8} className="world-map__bg" />
        {[1, 2, 3, 4, 5].map((index) => (
          <line key={`v${index}`} x1={(width / 6) * index} y1={0} x2={(width / 6) * index} y2={height} className="world-map__grid" />
        ))}
        {[1, 2, 3, 4, 5].map((index) => (
          <line key={`h${index}`} x1={0} y1={(height / 6) * index} x2={width} y2={(height / 6) * index} className="world-map__grid" />
        ))}
        {projected.map((point, index) => (
          <circle key={`${point.client_id}-${index}`} cx={point.x} cy={point.y} r={5} className="world-map__dot">
            <title>{`${point.username} · ${point.country_name} · ${point.ip ?? ''}`}</title>
          </circle>
        ))}
      </svg>
      {projected.length === 0 && <p className="hint">Нет точек с координатами.</p>}
    </div>
  );
}
