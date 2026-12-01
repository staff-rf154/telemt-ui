import { Navigate, Route, Routes } from 'react-router-dom';
import { ToasterComponent, ToasterProvider } from '@gravity-ui/uikit';
import { AuthProvider, useAuth } from './auth/AuthContext';
import { AppThemeProvider } from './theme/ThemeContext';
import { toaster } from './lib/toaster';
import { AppLayout } from './components/AppLayout';
import { RequireAuth } from './components/RequireAuth';
import { LoadingBlock } from './components/States';
import { LoginPage } from './pages/LoginPage';
import { SetupPage } from './pages/SetupPage';
import { OnboardingPage } from './pages/OnboardingPage';
import { ClientsPage } from './pages/ClientsPage';
import { ClientPage } from './pages/ClientPage';
import { TelemetryPage } from './pages/TelemetryPage';
import { TelemtConfigPage } from './pages/TelemtConfigPage';
import { AuditPage } from './pages/AuditPage';
import { RiskPage } from './pages/RiskPage';
import { SettingsPage } from './pages/SettingsPage';
import { ProfilePage } from './pages/ProfilePage';

export default function App() {
  return (
    <AppThemeProvider>
      <ToasterProvider toaster={toaster}>
        <AuthProvider>
          <AppRoutes />
          <ToasterComponent />
        </AuthProvider>
      </ToasterProvider>
    </AppThemeProvider>
  );
}

function AppRoutes() {
  const { isLoading, isAuthenticated, status } = useAuth();

  if (isLoading) {
    return (
      <div className="boot">
        <LoadingBlock text="Загрузка панели…" />
      </div>
    );
  }

  if (status?.setup_required) {
    return (
      <Routes>
        <Route path="/setup" element={<SetupPage />} />
        <Route path="*" element={<Navigate to="/setup" replace />} />
      </Routes>
    );
  }

  if (!isAuthenticated) {
    return (
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route path="*" element={<Navigate to="/login" replace />} />
      </Routes>
    );
  }

  return (
    <Routes>
      <Route
        path="/onboarding"
        element={
          <RequireAuth>
            <OnboardingPage />
          </RequireAuth>
        }
      />
      <Route
        element={
          <RequireAuth>
            <AppLayout />
          </RequireAuth>
        }
      >
        <Route path="/" element={<ClientsPage />} />
        <Route path="/clients/:id" element={<ClientPage />} />
        <Route path="/telemetry" element={<TelemetryPage />} />
        <Route path="/config" element={<TelemtConfigPage />} />
        <Route path="/audit" element={<AuditPage />} />
        <Route path="/risk" element={<RiskPage />} />
        <Route path="/settings" element={<SettingsPage />} />
        <Route path="/profile" element={<ProfilePage />} />
      </Route>
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  );
}
