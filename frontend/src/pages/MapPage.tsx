import { useEffect, useMemo, useRef, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Card, Label, Select } from '@gravity-ui/uikit';
import L from 'leaflet';
import { api } from '../api/client';
import type { MapPoint, MapPointsResponse } from '../api/types';
import { PageHeader } from '../components/PageHeader';
import { EmptyBlock, ErrorBlock, LoadingBlock } from '../components/States';
import { countryFlag, countryLabel, formatDateTime } from '../lib/format';

const periodOptions = [
  { value: '1', content: '24 часа' },
  { value: '7', content: '7 дней' },
  { value: '30', content: '30 дней' },
  { value: '90', content: '90 дней' },
  { value: '0', content: 'Всё время' },
];

function pointKey(point: MapPoint, index: number): string {
  return `${point.client_id}:${point.ip ?? 'hidden'}:${point.first_seen}:${index}`;
}

function displayIp(point: MapPoint): string {
  if (point.ip_hidden) return 'IP скрыт';
  return point.ip || '—';
}

function pointGeo(point: MapPoint): string {
  const flag = countryFlag(point.country_code);
  const country = point.country_code ? countryLabel(point.country_code, point.country_name) : 'Страна не определена';
  return flag ? `${flag} ${country}` : country;
}

function addTooltipLine(root: HTMLElement, label: string, value: string) {
  const row = document.createElement('div');
  row.className = 'map-tooltip__row';
  const labelEl = document.createElement('span');
  labelEl.className = 'map-tooltip__label';
  labelEl.textContent = label;
  const valueEl = document.createElement('span');
  valueEl.textContent = value;
  row.append(labelEl, valueEl);
  root.appendChild(row);
}

function buildTooltip(point: MapPoint, sequence?: number): HTMLElement {
  const root = document.createElement('div');
  root.className = 'map-tooltip';
  const title = document.createElement('div');
  title.className = 'map-tooltip__title';
  title.textContent = sequence ? `${sequence}. ${point.username}` : point.username;
  root.appendChild(title);
  addTooltipLine(root, 'IP', displayIp(point));
  addTooltipLine(root, 'Гео', pointGeo(point));
  if (point.asn) {
    addTooltipLine(root, 'ASN', point.operator ? `AS${point.asn} · ${point.operator}` : `AS${point.asn}`);
  }
  addTooltipLine(root, 'Впервые', formatDateTime(point.first_seen));
  addTooltipLine(root, 'Последний раз', formatDateTime(point.last_seen));
  if (point.active) {
    const active = document.createElement('div');
    active.className = 'map-tooltip__active';
    active.textContent = 'Активен сейчас';
    root.appendChild(active);
  }
  return root;
}

function bearing(a: L.LatLngTuple, b: L.LatLngTuple): number {
  const rad = Math.PI / 180;
  const lat1 = a[0] * rad;
  const lat2 = b[0] * rad;
  const dLon = (b[1] - a[1]) * rad;
  const y = Math.sin(dLon) * Math.cos(lat2);
  const x = Math.cos(lat1) * Math.sin(lat2) - Math.sin(lat1) * Math.cos(lat2) * Math.cos(dLon);
  return (Math.atan2(y, x) * 180) / Math.PI;
}

function normLonLng(a: L.LatLngTuple, b: L.LatLngTuple): L.LatLngTuple {
  let lonB = b[1];
  while (lonB - a[1] > 180) lonB -= 360;
  while (lonB - a[1] < -180) lonB += 360;
  return [b[0], lonB];
}

export function MapPage() {
  const [clientId, setClientId] = useState('');
  const [days, setDays] = useState('30');

  const query = useQuery({
    queryKey: ['map-points', clientId, days],
    queryFn: () => {
      const params = new URLSearchParams({ days });
      if (clientId) params.set('client_id', clientId);
      return api.get<MapPointsResponse>(`/api/map/points?${params.toString()}`);
    },
  });

  const data = query.data;
  const points = useMemo(
    () => (data?.points ?? []).filter((p) => Number.isFinite(p.latitude) && Number.isFinite(p.longitude)),
    [data?.points],
  );
  const clientOptions = useMemo(() => {
    const options = [{ value: '', content: 'Все клиенты' }];
    for (const client of data?.clients ?? []) {
      options.push({ value: client.id, content: `${client.username} (${client.points})` });
    }
    if (clientId && !options.some((option) => option.value === clientId)) {
      options.push({ value: clientId, content: 'Выбранный клиент' });
    }
    return options;
  }, [data?.clients, clientId]);

  const activeCount = points.filter((p) => p.active).length;
  const clientCount = new Set(points.map((p) => p.client_id)).size;
  const selected = clientId !== '';

  const mapElementRef = useRef<HTMLDivElement>(null);
  const mapRef = useRef<L.Map | null>(null);
  const layerRef = useRef<L.LayerGroup | null>(null);

  useEffect(() => {
    const element = mapElementRef.current;
    if (!element) return;
    const map = L.map(element, { minZoom: 2, worldCopyJump: true });
    L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png', {
      maxZoom: 19,
      attribution: '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>',
    }).addTo(map);
    map.setView([20, 0], 2);
    mapRef.current = map;
    layerRef.current = L.layerGroup().addTo(map);
    const observer = new ResizeObserver(() => map.invalidateSize());
    observer.observe(element);
    return () => {
      observer.disconnect();
      map.remove();
      mapRef.current = null;
      layerRef.current = null;
    };
  }, []);

  useEffect(() => {
    const map = mapRef.current;
    const layer = layerRef.current;
    if (!map || !layer) return;
    layer.clearLayers();
    if (points.length === 0) return;

    const coords: L.LatLngTuple[] = points.map((p) => [p.latitude, p.longitude]);
    if (selected && points.length > 1) {
      L.polyline(coords, {
        color: '#ff9800',
        weight: 3,
        opacity: 0.85,
        interactive: false,
      }).addTo(layer);
      for (let i = 0; i < coords.length - 1; i += 1) {
        const next = normLonLng(coords[i], coords[i + 1]);
        const angle = bearing(coords[i], next);
        const midpoint: L.LatLngTuple = [(coords[i][0] + next[0]) / 2, (coords[i][1] + next[1]) / 2];
        L.marker(midpoint, {
          interactive: false,
          keyboard: false,
          icon: L.divIcon({
            className: 'map-arrow',
            html: `<span style="transform: rotate(${angle.toFixed(1)}deg)">➤</span>`,
            iconSize: [18, 18],
            iconAnchor: [9, 9],
          }),
        }).addTo(layer);
      }
    }

    const bounds = L.latLngBounds([]);
    points.forEach((point, index) => {
      const coord: L.LatLngTuple = [point.latitude, point.longitude];
      bounds.extend(coord);
      const classes = ['map-marker'];
      if (selected) {
        classes.push('map-marker_number');
      } else {
        classes.push('map-marker_dot');
      }
      if (point.active) classes.push('map-marker_active');
      const html = selected ? `<span>${index + 1}</span>` : '';
      const size = selected ? 30 : 16;
      const marker = L.marker(coord, {
        icon: L.divIcon({
          className: 'map-marker-wrap',
          html: `<div class="${classes.join(' ')}">${html}</div>`,
          iconSize: [size, size],
          iconAnchor: [size / 2, size / 2],
        }),
        zIndexOffset: point.active ? 1000 : 0,
      });
      marker.bindTooltip(buildTooltip(point, selected ? index + 1 : undefined), {
        direction: 'top',
        offset: [0, -size / 2],
        opacity: 1,
      });
      marker.addTo(layer);
    });

    if (points.length === 1) {
      map.setView(coords[0], 8);
    } else {
      map.fitBounds(bounds, { padding: [48, 48], maxZoom: 11 });
    }
    const frame = requestAnimationFrame(() => map.invalidateSize());
    return () => cancelAnimationFrame(frame);
  }, [points, selected]);

  return (
    <div className="page map-page">
      <PageHeader
        title="Карта подключений"
        description="География IP-адресов из истории подключений. Для выбранного клиента точки соединены линией в порядке первого появления."
      />

      <Card view="filled" padding="l" className="panel">
        <div className="map-toolbar">
          <label className="map-filter">
            <span className="map-filter__label">Клиент</span>
            <Select
              value={[clientId]}
              options={clientOptions}
              onUpdate={(next) => setClientId(next[0] ?? '')}
              width="max"
              filterable={clientOptions.length > 8}
            />
          </label>
          <label className="map-filter">
            <span className="map-filter__label">Период</span>
            <Select
              value={[days]}
              options={periodOptions}
              onUpdate={(next) => setDays(next[0] ?? '30')}
              width="max"
            />
          </label>
          <div className="map-summary" aria-live="polite">
            <Label theme="normal" size="m">Точек: {data?.total ?? 0}</Label>
            <Label theme="info" size="m">Клиентов: {clientCount}</Label>
            <Label theme={activeCount > 0 ? 'success' : 'normal'} size="m">Активных: {activeCount}</Label>
          </div>
        </div>

        {data?.truncated && (
          <div className="hint">Показаны последние {points.length} точек из {data.total}. Сузьте период или выберите клиента.</div>
        )}

        {query.isLoading && <LoadingBlock text="Загрузка точек карты…" />}
        {query.isError && <ErrorBlock error={query.error} onRetry={() => void query.refetch()} />}
        {!query.isLoading && !query.isError && data && (
          <>
            {points.length === 0 ? (
              <EmptyBlock
                title="Нет точек для отображения"
                description="За выбранный период нет IP с определёнными координатами. Загрузите базу GeoLite2-City в настройках GeoIP или измените фильтры."
              />
            ) : (
              <div className={`map-layout${selected ? ' map-layout_with-side' : ''}`}>
                <div
                  ref={mapElementRef}
                  className="map-canvas"
                  role="region"
                  aria-label="Карта расположения IP-адресов"
                />
                {selected && (
                  <aside className="map-side" aria-label="Последовательность подключений">
                    <h2 className="map-side__title">Последовательность</h2>
                    <p className="hint">Номера совпадают с метками на карте. Активные IP выделены.</p>
                    <ol className="map-sequence">
                      {points.map((point, index) => (
                        <li key={pointKey(point, index)} className={`map-sequence__item${point.active ? ' map-sequence__item_active' : ''}`}>
                          <span className="map-sequence__num">{index + 1}</span>
                          <div className="map-sequence__body">
                            <div className="map-sequence__ip mono">{displayIp(point)}</div>
                            <div className="map-sequence__meta">
                              {pointGeo(point)}
                              {point.asn ? ` · AS${point.asn}${point.operator ? ` ${point.operator}` : ''}` : ''}
                            </div>
                            <div className="map-sequence__time">
                              {formatDateTime(point.first_seen)}
                              {point.active ? ' · активен' : ''}
                            </div>
                          </div>
                        </li>
                      ))}
                    </ol>
                  </aside>
                )}
              </div>
            )}
          </>
        )}
      </Card>
    </div>
  );
}
