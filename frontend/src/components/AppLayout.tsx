import { useEffect, useState } from 'react';
import { Outlet, useLocation, useNavigate } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { AsideHeader } from '@gravity-ui/navigation';
import { Button, Label } from '@gravity-ui/uikit';
import {
  ArrowRightFromSquare,
  ChartLine,
  Gear,
  ListCheck,
  Moon,
  Person,
  Persons,
  Shield,
  Sliders,
  Sun,
} from '@gravity-ui/icons';
import { useAuth } from '../auth/AuthContext';
import { useThemeMode } from '../theme/ThemeContext';
import { api } from '../api/client';
import type { TelemtStatusResponse } from '../api/types';

type MenuEntry = {
  id: string;
  title: string;
  path: string;
  icon: typeof Persons;
  adminOnly?: boolean;
};

const menu: MenuEntry[] = [
  { id: 'clients', title: 'Клиенты', path: '/', icon: Persons },
  { id: 'telemetry', title: 'Телеметрия', path: '/telemetry', icon: ChartLine },
  { id: 'config', title: 'Конфигурация telemt', path: '/config', icon: Sliders },
  { id: 'audit', title: 'Аудит', path: '/audit', icon: ListCheck, adminOnly: true },
  { id: 'risk', title: 'Риск', path: '/risk', icon: Shield },
  { id: 'settings', title: 'Настройки', path: '/settings', icon: Gear },
  { id: 'profile', title: 'Профиль', path: '/profile', icon: Person },
];

export function AppLayout() {
  const navigate = useNavigate();
  const location = useLocation();
  const { me, isAdmin, logout } = useAuth();
  const { resolved, setMode } = useThemeMode();
  const [compact, setCompact] = useState(() => localStorage.getItem('telemt-ui.compact') === '1');

  useEffect(() => {
    localStorage.setItem('telemt-ui.compact', compact ? '1' : '0');
  }, [compact]);

  const statusQuery = useQuery({
    queryKey: ['telemt-status'],
    queryFn: () => api.get<TelemtStatusResponse>('/api/telemt/status'),
    refetchInterval: 60_000,
    retry: false,
  });

  const connected = statusQuery.data?.telemt.connected;
  const isCurrent = (path: string) => (path === '/' ? location.pathname === '/' : location.pathname.startsWith(path));

  const items = menu
    .filter((entry) => !entry.adminOnly || isAdmin)
    .map((entry) => ({
      id: entry.id,
      title: entry.title,
      icon: entry.icon,
      current: isCurrent(entry.path),
      onItemClick: () => navigate(entry.path),
    }));

  return (
    <AsideHeader
      compact={compact}
      onChangeCompact={setCompact}
      logo={{ text: 'telemt-ui', onClick: () => navigate('/') }}
      menuItems={items}
      renderContent={() => (
        <div className="layout">
          <header className="topbar">
            <div className="topbar__status">
              {statusQuery.data ? (
                <Label theme={connected ? 'success' : 'warning'} size="s">
                  {connected ? `telemt ${statusQuery.data.telemt.version ?? ''}`.trim() : 'telemt недоступен'}
                </Label>
              ) : (
                <Label theme="unknown" size="s">
                  telemt: проверка…
                </Label>
              )}
            </div>
            <div className="topbar__actions">
              <Button
                view="flat"
                size="s"
                onClick={() => setMode(resolved === 'dark' || resolved === 'dark-hc' ? 'light' : 'dark')}
                aria-label="Переключить тему"
                title="Переключить тему"
              >
                {resolved === 'dark' || resolved === 'dark-hc' ? <Sun /> : <Moon />}
              </Button>
              <span className="topbar__user">
                {me?.user.username}
                <Label theme={me?.user.role === 'admin' ? 'info' : 'normal'} size="s">
                  {me?.user.role === 'admin' ? 'админ' : 'наблюдатель'}
                </Label>
              </span>
              <Button view="outlined" size="s" onClick={() => void logout()} aria-label="Выйти">
                <Button.Icon>
                  <ArrowRightFromSquare />
                </Button.Icon>
                Выйти
              </Button>
            </div>
          </header>
          <main className="layout__content" id="main-content">
            <Outlet />
          </main>
        </div>
      )}
    />
  );
}
