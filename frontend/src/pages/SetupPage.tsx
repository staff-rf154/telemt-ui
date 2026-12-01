import { useState, type FormEvent } from 'react';
import { Navigate, useNavigate } from 'react-router-dom';
import { Alert, Button, Card, Text, TextInput } from '@gravity-ui/uikit';
import { useAuth } from '../auth/AuthContext';
import { notifySuccess } from '../lib/toaster';

export function SetupPage() {
  const { status, isAuthenticated, setup } = useAuth();
  const navigate = useNavigate();
  const [username, setUsername] = useState('admin');
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  if (isAuthenticated) {
    return <Navigate to="/" replace />;
  }
  if (status && !status.setup_required) {
    return <Navigate to="/login" replace />;
  }

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setError(null);
    if (password !== confirm) {
      setError('Пароли не совпадают');
      return;
    }
    setLoading(true);
    try {
      await setup(username.trim(), password);
      notifySuccess('Администратор создан. Настройте подключение к telemt.', 'Готово');
      navigate('/onboarding', { replace: true });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Не удалось создать администратора');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="auth-page">
      <Card view="filled" padding="xl" className="auth-card">
        <div className="auth-card__brand">
          <Text variant="header-2" as="h1">
            Первый запуск
          </Text>
          <Text variant="body-1" color="secondary">
            Создайте учётную запись администратора telemt-ui.
          </Text>
        </div>
        <form className="form" onSubmit={submit}>
          <TextInput size="l" label="Имя пользователя" value={username} onUpdate={setUsername} autoComplete="username" />
          <TextInput
            size="l"
            type="password"
            label="Пароль"
            note="Минимум 12 символов. Используйте менеджер паролей."
            value={password}
            onUpdate={setPassword}
            autoComplete="new-password"
          />
          <TextInput
            size="l"
            type="password"
            label="Повторите пароль"
            value={confirm}
            onUpdate={setConfirm}
            autoComplete="new-password"
          />
          {error && <Alert theme="danger" message={error} />}
          <Button type="submit" view="action" size="l" loading={loading} width="max">
            Создать администратора
          </Button>
        </form>
        <Text variant="caption-2" color="secondary">
          После создания администратора откроется мастер подключения к Control API telemt.
        </Text>
      </Card>
    </div>
  );
}
