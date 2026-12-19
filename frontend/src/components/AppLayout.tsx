import { useEffect, useState } from 'react';
import { Outlet, useLocation, useNavigate } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { AsideHeader } from '@gravity-ui/navigation';
import { Button, Drawer, Label } from '@gravity-ui/uikit';
import {
  ArrowRightFromSquare,
  Bars,
  Gear,
  ListCheck,
  Megaphone,
  Moon,
  Person,
  MapPin,
  Persons,
  Sliders,
  Sun,
  Xmark,
} from '@gravity-ui/icons';
import { useAuth } from '../auth/AuthContext';
import { useThemeMode } from '../theme/ThemeContext';
import { useMediaQuery } from '../lib/hooks';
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
  { id: 'map', title: 'Карта', path: '/map', icon: MapPin },
  { id: 'config', title: 'Конфигурация telemt', path: '/config', icon: Sliders },
  { id: 'sponsors', title: 'Спонсоры', path: '/sponsors', icon: Megaphone },
  { id: 'audit', title: 'Аудит', path: '/audit', icon: ListCheck, adminOnly: true },
  { id: 'settings', title: 'Настройки', path: '/settings', icon: Gear },
  { id: 'profile', title: 'Профиль', path: '/profile', icon: Person },
];

export function AppLayout() {
  const navigate = useNavigate();
  const location = useLocation();
  const { me, isAdmin, logout } = useAuth();
  const { resolved, setMode } = useThemeMode();
  const isMobile = useMediaQuery('(max-width: 960px)');
  const [compact, setCompact] = useState(() => localStorage.getItem('telemt-ui.compact') === '1');
  const [menuOpen, setMenuOpen] = useState(false);

  useEffect(() => {
    localStorage.setItem('telemt-ui.compact', compact ? '1' : '0');
  }, [compact]);

  useEffect(() => {
    setMenuOpen(false);
  }, [location.pathname]);

  const statusQuery = useQuery({
    queryKey: ['telemt-status'],
    queryFn: () => api.get<TelemtStatusResponse>('/api/telemt/status'),
    refetchInterval: 60_000,
    retry: false,
  });

  const connected = statusQuery.data?.telemt.connected;
  const isCurrent = (path: string) => (path === '/' ? location.pathname === '/' : location.pathname.startsWith(path));
  const isDark = resolved === 'dark' || resolved === 'dark-hc';
  const toggleTheme = () => setMode(isDark ? 'light' : 'dark');

  const statusText = statusQuery.data
    ? connected
      ? `telemt ${statusQuery.data.telemt.version ?? ''}`.trim()
      : 'telemt недоступен'
    : 'проверка telemt';
  const statusState = statusQuery.data ? (connected ? 'ok' : 'warn') : 'pending';

  const visibleMenu = menu.filter((entry) => !entry.adminOnly || isAdmin);
  const items = visibleMenu.map((entry) => ({
    id: entry.id,
    title: entry.title,
    icon: entry.icon,
    current: isCurrent(entry.path),
    onItemClick: () => navigate(entry.path),
  }));

  const page = (
    <main className="layout__content" id="main-content">
      <Outlet />
    </main>
  );

  if (isMobile) {
    return (
      <>
        <div className="layout">
          <header className="mobile-header">
            <Button view="flat" size="l" onClick={() => setMenuOpen(true)} aria-label="Открыть меню" title="Меню">
              <Button.Icon>
                <Bars />
              </Button.Icon>
            </Button>
            <button type="button" className="mobile-header__logo" onClick={() => navigate('/')}>
              telemt-ui
            </button>
            <div className="mobile-header__actions">
              <span
                className={`conn-dot conn-dot_${statusState}`}
                role="status"
                aria-label={statusText}
                title={statusText}
              />
              <Button
                view="flat"
                size="s"
                onClick={toggleTheme}
                aria-label="Переключить тему"
                title="Переключить тему"
              >
                {isDark ? <Sun /> : <Moon />}
              </Button>
              <Button view="flat" size="s" onClick={() => void logout()} aria-label="Выйти" title="Выйти">
                <Button.Icon>
                  <ArrowRightFromSquare />
                </Button.Icon>
              </Button>
            </div>
          </header>
          {page}
        </div>

        <Drawer
          open={menuOpen}
          onOpenChange={setMenuOpen}
          placement="left"
          size={280}
          contentOverflow="auto"
          className="mobile-drawer"
          contentClassName="mobile-drawer__content"
        >
          <div className="mobile-menu">
            <div className="mobile-menu__head">
              <span className="mobile-menu__brand">telemt-ui</span>
              <Button view="flat" size="s" onClick={() => setMenuOpen(false)} aria-label="Закрыть меню">
                <Button.Icon>
                  <Xmark />
                </Button.Icon>
              </Button>
            </div>

            <div className="mobile-menu__status">
              <span className={`conn-dot conn-dot_${statusState}`} aria-hidden="true" />
              <span>{statusText}</span>
            </div>

            <nav className="mobile-menu__nav" aria-label="Основная навигация">
              {visibleMenu.map((entry) => {
                const Icon = entry.icon;
                const active = isCurrent(entry.path);
                return (
                  <button
                    key={entry.id}
                    type="button"
                    className={`mobile-menu__item${active ? ' mobile-menu__item_active' : ''}`}
                    aria-current={active ? 'page' : undefined}
                    onClick={() => {
                      navigate(entry.path);
                      setMenuOpen(false);
                    }}
                  >
                    <Icon />
                    <span>{entry.title}</span>
                  </button>
                );
              })}
            </nav>

            <div className="mobile-menu__footer">
              <div className="mobile-menu__user">
                <span>{me?.user.username}</span>
                <Label theme={me?.user.role === 'admin' ? 'info' : 'normal'} size="s">
                  {me?.user.role === 'admin' ? 'админ' : 'наблюдатель'}
                </Label>
              </div>
              <div className="mobile-menu__actions">
                <Button view="outlined" size="s" onClick={toggleTheme}>
                  {isDark ? 'Светлая тема' : 'Тёмная тема'}
                </Button>
                <Button view="outlined" size="s" onClick={() => void logout()}>
                  Выйти
                </Button>
              </div>
            </div>
          </div>
        </Drawer>
      </>
    );
  }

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
                onClick={toggleTheme}
                aria-label="Переключить тему"
                title="Переключить тему"
              >
                {isDark ? <Sun /> : <Moon />}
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
          {page}
        </div>
      )}
    />
  );
}
