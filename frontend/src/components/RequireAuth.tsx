import { Navigate, useLocation } from 'react-router-dom';
import type { ReactNode } from 'react';
import { useAuth } from '../auth/AuthContext';
import { LoadingBlock } from './States';

export function RequireAuth({ children }: { children: ReactNode }) {
  const { isLoading, isAuthenticated, me } = useAuth();
  const location = useLocation();

  if (isLoading) {
    return <LoadingBlock text="Проверка сессии…" />;
  }
  if (!isAuthenticated) {
    return <Navigate to="/login" replace state={{ from: location.pathname }} />;
  }
  if (me?.onboarding_required && location.pathname !== '/onboarding') {
    return <Navigate to="/onboarding" replace />;
  }
  return <>{children}</>;
}

export function RequireAdmin({ children }: { children: ReactNode }) {
  const { isAdmin } = useAuth();
  if (!isAdmin) {
    return (
      <div className="state-block" role="alert">
        Нужны права администратора.
      </div>
    );
  }
  return <>{children}</>;
}
