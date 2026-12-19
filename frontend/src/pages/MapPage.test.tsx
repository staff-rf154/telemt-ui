import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { MapPoint, MapPointsResponse } from '../api/types';
import { MapPage } from './MapPage';

const apiMock = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock('../api/client', () => ({ api: apiMock }));

vi.mock('@gravity-ui/uikit', () => ({
  Alert: ({ title, message }: { title?: string; message?: string }) => (
    <div>
      {title}
      {message}
    </div>
  ),
  Button: ({ children, onClick }: { children?: unknown; onClick?: () => void }) => (
    <button type="button" onClick={onClick}>
      {children as never}
    </button>
  ),
  Loader: () => <span>…</span>,
  Card: ({ children, className }: { children?: unknown; className?: string }) => (
    <div className={className}>{children as never}</div>
  ),
  Label: ({ children }: { children?: unknown }) => <span>{children as never}</span>,
  Select: ({
    value,
    options,
    onUpdate,
  }: {
    value: string[];
    options: { value: string; content: string }[];
    onUpdate: (next: string[]) => void;
  }) => (
    <select value={value[0] ?? ''} onChange={(event) => onUpdate([event.target.value])}>
      {options.map((option) => (
        <option key={option.value} value={option.value}>
          {option.content}
        </option>
      ))}
    </select>
  ),
}));

const leafletState = vi.hoisted(() => ({
  maps: [] as any[],
  markers: [] as any[],
  polylines: [] as any[],
}));

vi.mock('leaflet', () => {
  class FakeMarker {
    coord: [number, number];
    element: HTMLDivElement;
    handlers: Record<string, () => void> = {};
    popupOpen = false;
    popupContent: unknown = null;
    zIndex = 0;

    constructor(coord: [number, number]) {
      this.coord = coord;
      this.element = document.createElement('div');
      const inner = document.createElement('div');
      inner.className = 'map-marker';
      this.element.appendChild(inner);
      leafletState.markers.push(this);
    }

    addTo() {
      return this;
    }
    bindTooltip() {
      return this;
    }
    bindPopup(content: unknown) {
      this.popupContent = content;
      return this;
    }
    on(event: string, handler: () => void) {
      this.handlers[event] = handler;
      return this;
    }
    getElement() {
      return this.element;
    }
    openPopup() {
      this.popupOpen = true;
      return this;
    }
    closePopup() {
      this.popupOpen = false;
      this.handlers.popupclose?.();
      return this;
    }
    isPopupOpen() {
      return this.popupOpen;
    }
    setZIndexOffset(value: number) {
      this.zIndex = value;
      return this;
    }
    getLatLng() {
      return { lat: this.coord[0], lng: this.coord[1] };
    }
    inner() {
      return this.element.querySelector('.map-marker') as HTMLElement;
    }
  }

  const api = {
    map: vi.fn((element: HTMLElement) => {
      const map = {
        element,
        setView: vi.fn(),
        fitBounds: vi.fn(),
        panTo: vi.fn(),
        invalidateSize: vi.fn(),
        remove: vi.fn(),
        getZoom: vi.fn(() => 5),
      };
      leafletState.maps.push(map);
      return map;
    }),
    tileLayer: vi.fn(() => ({ addTo: vi.fn() })),
    layerGroup: vi.fn(() => {
      const layer = { addTo: vi.fn(() => layer), clearLayers: vi.fn() };
      return layer;
    }),
    polyline: vi.fn((coords: [number, number][], options: unknown) => {
      const line = { coords, options, addTo: vi.fn(() => line) };
      leafletState.polylines.push(line);
      return line;
    }),
    marker: vi.fn((coord: [number, number]) => new FakeMarker(coord)),
    divIcon: vi.fn((options: unknown) => options),
    latLngBounds: vi.fn(() => {
      const bounds = { extend: vi.fn(() => bounds) };
      return bounds;
    }),
  };
  return { default: api };
});

function makePoint(overrides: Partial<MapPoint>): MapPoint {
  return {
    client_id: 'c1',
    username: 'alice',
    ip: '203.0.113.10',
    country_code: 'RU',
    country_name: 'Россия',
    city: 'Москва',
    asn: 64501,
    operator: 'Operator',
    latitude: 55.7,
    longitude: 37.6,
    first_seen: '2026-12-01T10:00:00Z',
    last_seen: '2026-12-02T10:00:00Z',
    active: false,
    ...overrides,
  };
}

const allResponse: MapPointsResponse = {
  points: [
    makePoint({}),
    makePoint({
      client_id: 'c2',
      username: 'bob',
      ip: '198.51.100.2',
      latitude: 40.7,
      longitude: -74.0,
    }),
  ],
  clients: [
    { id: 'c1', username: 'alice', points: 2 },
    { id: 'c2', username: 'bob', points: 1 },
  ],
  total: 2,
  truncated: false,
  days: 30,
};

const aliceResponse: MapPointsResponse = {
  points: [
    makePoint({}),
    makePoint({
      ip: '203.0.113.20',
      latitude: 52.5,
      longitude: 13.4,
      first_seen: '2026-12-03T10:00:00Z',
      last_seen: '2026-12-04T10:00:00Z',
    }),
  ],
  clients: allResponse.clients,
  total: 2,
  truncated: false,
  days: 30,
  client_id: 'c1',
};

function renderPage() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <MapPage />
    </QueryClientProvider>,
  );
}

describe('MapPage', () => {
  beforeEach(() => {
    leafletState.maps.length = 0;
    leafletState.markers.length = 0;
    leafletState.polylines.length = 0;
    apiMock.get.mockReset();
  });

  afterEach(() => {
    cleanup();
  });

  it('сохраняет карту при выборе клиента, рисует линию и открывает карточку точки', async () => {
    let resolveAlice: ((value: MapPointsResponse) => void) | null = null;
    apiMock.get.mockImplementation((url: string) => {
      if (url.includes('/api/map/address')) {
        return Promise.resolve({ address: 'Красный проспект, 1', street: 'Красный проспект', house: '1' });
      }
      if (url.includes('client_id=c1')) {
        return new Promise<MapPointsResponse>((resolve) => {
          resolveAlice = resolve;
        });
      }
      return Promise.resolve(allResponse);
    });

    renderPage();

    const canvas = await screen.findByRole('region', { name: 'Карта расположения IP-адресов' });
    await waitFor(() => {
      expect(leafletState.markers.filter((marker) => marker.popupContent)).toHaveLength(2);
    });
    expect(leafletState.maps).toHaveLength(1);
    expect(leafletState.polylines).toHaveLength(0);

    fireEvent.change(screen.getByLabelText('Клиент'), { target: { value: 'c1' } });

    await waitFor(() => expect(resolveAlice).not.toBeNull());
    expect(screen.getByRole('region', { name: 'Карта расположения IP-адресов' })).toBe(canvas);
    expect(canvas.isConnected).toBe(true);
    expect(leafletState.maps).toHaveLength(1);

    resolveAlice!(aliceResponse);

    await screen.findByRole('heading', { name: 'Последовательность' });
    expect(screen.getByRole('region', { name: 'Карта расположения IP-адресов' })).toBe(canvas);
    expect(leafletState.maps).toHaveLength(1);
    await waitFor(() => expect(leafletState.polylines).toHaveLength(1));
    expect(leafletState.polylines[0].coords).toEqual([
      [55.7, 37.6],
      [52.5, 13.4],
    ]);

    const firstButton = screen.getByRole('button', { name: /203\.0\.113\.10/ });
    fireEvent.click(firstButton);

    await waitFor(() => {
      const marker = leafletState.markers
        .filter((item) => item.popupContent && item.coord[0] === 55.7 && item.coord[1] === 37.6)
        .at(-1);
      expect(marker?.popupOpen).toBe(true);
      expect(marker?.inner().classList.contains('map-marker_selected')).toBe(true);
      const text = (marker?.popupContent as HTMLElement).textContent ?? '';
      expect(text).toContain('Россия');
      expect(text).toContain('Москва');
      expect(text).toContain('Красный проспект, 1');
    });
    expect(firstButton.getAttribute('aria-pressed')).toBe('true');
    expect(leafletState.maps[0].panTo).toHaveBeenCalled();

    const secondButton = screen.getByRole('button', { name: /203\.0\.113\.20/ });
    fireEvent.click(secondButton);
    await waitFor(() => {
      const marker = leafletState.markers
        .filter((item) => item.popupContent && item.coord[0] === 52.5 && item.coord[1] === 13.4)
        .at(-1);
      expect(marker?.popupOpen).toBe(true);
    });
    expect(secondButton.getAttribute('aria-pressed')).toBe('true');

    const secondMarker = leafletState.markers
      .filter((item) => item.popupContent && item.coord[0] === 52.5 && item.coord[1] === 13.4)
      .at(-1);
    act(() => {
      secondMarker.closePopup();
    });
    await waitFor(() => expect(secondButton.getAttribute('aria-pressed')).toBe('false'));
    expect(secondMarker.inner().classList.contains('map-marker_selected')).toBe(false);
  });
});
