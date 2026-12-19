import { useState } from 'react';
import { useAuth } from '../auth/AuthContext';
import { PageHeader } from '../components/PageHeader';
import { ConnectionSection } from './settings/ConnectionSection';
import { BackupsSection } from './settings/BackupsSection';
import { TLSSection } from './settings/TLSSection';
import { GeoIPSection } from './settings/GeoIPSection';
import { UsersSection } from './settings/UsersSection';

type Tab = 'connection' | 'backups' | 'tls' | 'geoip' | 'users';

const allTabs: Array<{ id: Tab; title: string; adminOnly: boolean }> = [
  { id: 'connection', title: 'Подключение', adminOnly: false },
  { id: 'backups', title: 'Резервные копии', adminOnly: false },
  { id: 'tls', title: 'Сертификат', adminOnly: false },
  { id: 'geoip', title: 'GeoIP', adminOnly: true },
  { id: 'users', title: 'Пользователи', adminOnly: true },
];

export function SettingsPage() {
  const { isAdmin } = useAuth();
  const [tab, setTab] = useState<Tab>('connection');
  const tabs = allTabs.filter((item) => isAdmin || !item.adminOnly);

  return (
    <div className="page">
      <PageHeader
        title="Настройки"
        description="Подключение к telemt, публичные ссылки, резервные копии, сертификат панели, базы GeoIP и пользователи."
        crumbs={[{ label: 'Главная' }, { label: 'Настройки' }]}
      />

      <div className="tabs" role="tablist" aria-label="Разделы настроек">
        {tabs.map((item) => (
          <button
            key={item.id}
            type="button"
            role="tab"
            id={`settings-tab-${item.id}`}
            aria-selected={tab === item.id}
            aria-controls={`settings-panel-${item.id}`}
            className={`tabs__tab${tab === item.id ? ' tabs__tab_active' : ''}`}
            onClick={() => setTab(item.id)}
          >
            {item.title}
          </button>
        ))}
      </div>

      <div role="tabpanel" id={`settings-panel-${tab}`} aria-labelledby={`settings-tab-${tab}`}>
        {tab === 'connection' && <ConnectionSection />}
        {tab === 'backups' && <BackupsSection />}
        {tab === 'tls' && <TLSSection />}
        {tab === 'geoip' && <GeoIPSection />}
        {tab === 'users' && <UsersSection />}
      </div>
    </div>
  );
}
