import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from './App';

function jsonResponse(payload: unknown, status = 200) {
  return {
    ok: status >= 200 && status < 300,
    status,
    statusText: status === 200 ? 'OK' : 'Error',
    headers: new Headers({ 'Content-Type': 'application/json' }),
    text: async () => JSON.stringify(payload),
    json: async () => payload,
  } as Response;
}

function renderApp(path = '/login') {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={[path]}>
        <App />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe('App', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn());
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('показывает форму входа, если пользователь не авторизован', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse({ setup_required: false, authenticated: false }));
    renderApp('/login');

    expect(await screen.findByText('Вход в панель управления telemt')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Войти' })).toBeInTheDocument();
    expect(screen.getByLabelText('Имя пользователя').tagName).toBe('INPUT');
    expect(screen.getByText('Имя пользователя').closest('.g-text-input')).toBeNull();
  });

  it('перенаправляет на первичную настройку, если администратор ещё не создан', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse({ setup_required: true, authenticated: false }));
    renderApp('/login');

    expect(await screen.findByText('Первый запуск')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Создать администратора' })).toBeInTheDocument();
  });

  it('после входа открывает список клиентов', async () => {
    vi.mocked(fetch).mockImplementation(async (input) => {
      const url = String(input);
      if (url.includes('/api/auth/status')) {
        return jsonResponse({ setup_required: false, authenticated: true });
      }
      if (url.includes('/api/auth/me')) {
        return jsonResponse({
          user: { id: 'u1', username: 'admin', role: 'admin', disabled: false, created_at: '2026-01-01T00:00:00Z', totp_enabled: false },
          csrf_token: 'csrf',
          onboarding_required: false,
          totp_enabled: false,
          viewer_show_ip: true,
          telemt_configured: true,
        });
      }
      if (url.includes('/api/clients')) {
        return jsonResponse({ clients: [], total: 0, page: 1, page_size: 25, clients_total: 0, clients_enabled: 0, traffic_total: 0 });
      }
      if (url.includes('/api/telemt/status')) {
        return jsonResponse({ telemt: { api_url: '', token_set: false, connected: false } });
      }
      return jsonResponse({});
    });

    renderApp('/');

    expect(await screen.findByRole('heading', { name: 'Клиенты' })).toBeInTheDocument();
    await waitFor(() => expect(screen.getByText('Клиентов пока нет')).toBeInTheDocument());
  });

  it('на узком экране показывает нижнюю навигацию вместо сайдбара', async () => {
    vi.spyOn(window, 'matchMedia').mockImplementation(
      (query: string) =>
        ({
          matches: true,
          media: query,
          onchange: null,
          addListener: () => {},
          removeListener: () => {},
          addEventListener: () => {},
          removeEventListener: () => {},
          dispatchEvent: () => false,
        }) as unknown as MediaQueryList,
    );

    vi.mocked(fetch).mockImplementation(async (input) => {
      const url = String(input);
      if (url.includes('/api/auth/status')) {
        return jsonResponse({ setup_required: false, authenticated: true });
      }
      if (url.includes('/api/auth/me')) {
        return jsonResponse({
          user: { id: 'u1', username: 'admin', role: 'admin', disabled: false, created_at: '2026-01-01T00:00:00Z', totp_enabled: false },
          csrf_token: 'csrf',
          onboarding_required: false,
          totp_enabled: false,
          viewer_show_ip: true,
          telemt_configured: true,
        });
      }
      if (url.includes('/api/clients')) {
        return jsonResponse({ clients: [], total: 0, page: 1, page_size: 25, clients_total: 0, clients_enabled: 0, traffic_total: 0 });
      }
      if (url.includes('/api/telemt/status')) {
        return jsonResponse({ telemt: { api_url: '', token_set: false, connected: false } });
      }
      return jsonResponse({});
    });

    renderApp('/');

    const nav = await screen.findByRole('navigation', { name: 'Основная навигация' });
    expect(nav).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Клиенты' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Карта' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Конфиг' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Спонсоры' })).toBeInTheDocument();
    expect(screen.queryByRole('navigation', { name: 'Дополнительная навигация' })).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Ещё' }));
    expect(await screen.findByRole('button', { name: 'Настройки' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Профиль' })).toBeInTheDocument();
  });
});
