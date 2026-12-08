import { useState, type FormEvent } from 'react';
import { Navigate, useLocation, useNavigate } from 'react-router-dom';
import { Alert, Button, Card, Text, TextInput } from '@gravity-ui/uikit';
import { useAuth } from '../auth/AuthContext';
import { ApiError } from '../api/client';
import { Field } from '../components/Field';
import { notifySuccess } from '../lib/toaster';

export function LoginPage() {
  const { status, isAuthenticated, login } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');
  const [needsTotp, setNeedsTotp] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  if (isAuthenticated) {
    return <Navigate to="/" replace />;
  }
  if (status?.setup_required) {
    return <Navigate to="/setup" replace />;
  }

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setError(null);
    setLoading(true);
    try {
      await login(username.trim(), password, totpCode.trim() || undefined);
      notifySuccess('Вы вошли в систему', 'Добро пожаловать');
      const from = (location.state as { from?: string } | null)?.from;
      navigate(from && from !== '/login' ? from : '/', { replace: true });
    } catch (err) {
      if (err instanceof ApiError && err.code === 'totp_required') {
        setNeedsTotp(true);
        setError('Введите код из приложения-аутентификатора');
      } else {
        setError(err instanceof Error ? err.message : 'Не удалось войти');
      }
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="auth-page">
      <Card view="filled" padding="xl" className="auth-card">
        <div className="auth-card__brand">
          <Text variant="header-2" as="h1">
            telemt-ui
          </Text>
          <Text variant="body-1" color="secondary">
            Вход в панель управления telemt
          </Text>
        </div>
        <form className="form" onSubmit={submit}>
          <Field label="Имя пользователя" htmlFor="login-username">
            <TextInput
              id="login-username"
              size="l"
              value={username}
              onUpdate={setUsername}
              autoComplete="username"
              autoFocus
            />
          </Field>
          <Field label="Пароль" htmlFor="login-password">
            <TextInput
              id="login-password"
              size="l"
              type="password"
              value={password}
              onUpdate={setPassword}
              autoComplete="current-password"
            />
          </Field>
          {needsTotp && (
            <Field label="Код 2FA" htmlFor="login-totp">
              <TextInput
                id="login-totp"
                size="l"
                note="Шесть цифр из приложения-аутентификатора или резервный код"
                value={totpCode}
                onUpdate={setTotpCode}
                autoComplete="one-time-code"
                autoFocus
              />
            </Field>
          )}
          {error && <Alert theme="danger" message={error} />}
          <Button type="submit" view="action" size="l" loading={loading} width="max">
            Войти
          </Button>
        </form>
        <Text variant="caption-2" color="secondary">
          Доступ ограничен сетями из TELEMT_UI_ALLOWED_CIDRS. Если вы видите эту страницу, ваш адрес разрешён.
        </Text>
      </Card>
    </div>
  );
}
