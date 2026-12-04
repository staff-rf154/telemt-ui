import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Alert, Button, Card, Dialog, Label, Select, Switch, TextInput } from '@gravity-ui/uikit';
import { api, ApiError } from '../../api/client';
import type { Role, SessionInfo, User } from '../../api/types';
import { useAuth } from '../../auth/AuthContext';
import { Field } from '../../components/Field';
import { DataTable, type Column } from '../../components/DataTable';
import { EmptyBlock, ErrorBlock, LoadingBlock } from '../../components/States';
import { ConfirmDialog } from '../../components/ConfirmDialog';
import { formatDateTime } from '../../lib/format';
import { notifyError, notifySuccess } from '../../lib/toaster';

export function UsersSection() {
  const { isAdmin, me } = useAuth();
  const queryClient = useQueryClient();
  const [createOpen, setCreateOpen] = useState(false);
  const [passwordTarget, setPasswordTarget] = useState<User | null>(null);
  const [sessionsTarget, setSessionsTarget] = useState<User | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<User | null>(null);
  const [deleting, setDeleting] = useState(false);

  const usersQuery = useQuery({
    queryKey: ['users'],
    queryFn: () => api.get<{ users: User[] | null }>('/api/users'),
    enabled: isAdmin,
  });

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['users'] });

  const update = async (user: User, patch: { role?: Role; disabled?: boolean }) => {
    try {
      await api.put(`/api/users/${user.id}`, patch);
      notifySuccess('Пользователь обновлён');
      await invalidate();
    } catch (err) {
      notifyError(err instanceof Error ? err.message : 'Не удалось обновить пользователя');
    }
  };

  const remove = async () => {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await api.del(`/api/users/${deleteTarget.id}`);
      notifySuccess('Пользователь удалён');
      setDeleteTarget(null);
      await invalidate();
    } catch (err) {
      notifyError(err instanceof Error ? err.message : 'Не удалось удалить пользователя');
    } finally {
      setDeleting(false);
    }
  };

  if (!isAdmin) {
    return (
      <Card view="filled" padding="l" className="panel">
        <EmptyBlock title="Доступ ограничен" description="Управление пользователями доступно администраторам." />
      </Card>
    );
  }

  const users = usersQuery.data?.users ?? [];

  const columns: Column<User>[] = [
    {
      key: 'username',
      title: 'Пользователь',
      render: (row) => (
        <span>
          {row.username} {row.id === me?.user.id && <Label theme="info" size="s">вы</Label>}
        </span>
      ),
    },
    {
      key: 'role',
      title: 'Роль',
      render: (row) => (
        <Select
          value={[row.role]}
          onUpdate={(value) => void update(row, { role: (value[0] as Role) ?? 'viewer' })}
          options={[
            { value: 'admin', content: 'Администратор' },
            { value: 'viewer', content: 'Наблюдатель' },
          ]}
          width="auto"
        />
      ),
    },
    {
      key: 'disabled',
      title: 'Активен',
      render: (row) => <Switch checked={!row.disabled} onUpdate={(value) => void update(row, { disabled: !value })} />,
    },
    {
      key: 'totp',
      title: '2FA',
      hideOnMobile: true,
      render: (row) => (row.totp_enabled ? <Label theme="success" size="s">включена</Label> : <Label theme="unknown" size="s">выключена</Label>),
    },
    { key: 'last_login', title: 'Последний вход', hideOnMobile: true, render: (row) => formatDateTime(row.last_login_at) },
    { key: 'last_ip', title: 'Последний IP', hideOnMobile: true, render: (row) => row.last_ip || '—' },
    {
      key: 'actions',
      title: '',
      align: 'right',
      render: (row) => (
        <div className="row-actions">
          <Button view="flat" size="s" onClick={() => setSessionsTarget(row)}>
            Сессии
          </Button>
          <Button view="flat" size="s" onClick={() => setPasswordTarget(row)}>
            Пароль
          </Button>
          <Button view="flat" size="s" disabled={row.id === me?.user.id} onClick={() => setDeleteTarget(row)}>
            Удалить
          </Button>
        </div>
      ),
    },
  ];

  return (
    <Card view="filled" padding="l" className="panel">
      <div className="panel__head">
        <h2 className="panel__title">Пользователи</h2>
        <Button view="action" onClick={() => setCreateOpen(true)}>
          Добавить пользователя
        </Button>
      </div>
      <p className="hint">Администраторы управляют настройками и клиентами. Наблюдатели видят данные, но не могут их менять.</p>
      {usersQuery.isLoading && <LoadingBlock text="Загрузка пользователей…" />}
      {usersQuery.isError && <ErrorBlock error={usersQuery.error} onRetry={() => void usersQuery.refetch()} />}
      {usersQuery.data && (
        <DataTable
          columns={columns}
          rows={users}
          rowKey={(row) => row.id}
          caption="Пользователи панели"
          empty={<EmptyBlock title="Пользователей нет" />}
        />
      )}

      {createOpen && (
        <CreateUserDialog
          onClose={() => setCreateOpen(false)}
          onCreated={() => {
            setCreateOpen(false);
            void invalidate();
          }}
        />
      )}
      {passwordTarget && (
        <ResetPasswordDialog
          user={passwordTarget}
          onClose={() => setPasswordTarget(null)}
          onSaved={() => setPasswordTarget(null)}
        />
      )}
      {sessionsTarget && <SessionsDialog user={sessionsTarget} onClose={() => setSessionsTarget(null)} />}

      <ConfirmDialog
        open={deleteTarget !== null}
        title="Удалить пользователя?"
        description={`Учётная запись «${deleteTarget?.username ?? ''}» и её сессии будут удалены.`}
        danger
        loading={deleting}
        confirmLabel="Удалить"
        onClose={() => setDeleteTarget(null)}
        onConfirm={() => void remove()}
      />
    </Card>
  );
}

function CreateUserDialog({ onClose, onCreated }: { onClose: () => void; onCreated: () => void }) {
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [role, setRole] = useState<Role>('viewer');
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const save = async () => {
    setSaving(true);
    setError(null);
    setFields({});
    try {
      await api.post('/api/users', { username: username.trim(), password, role });
      notifySuccess('Пользователь создан');
      onCreated();
    } catch (err) {
      if (err instanceof ApiError) {
        setFields(err.fields ?? {});
        setError(err.message);
      } else {
        setError('Не удалось создать пользователя');
      }
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog open onOpenChange={(value) => !value && onClose()} maxWidth="s">
      <Dialog.Header caption="Новый пользователь" />
      <Dialog.Body>
        <div className="form">
          <Field label="Имя пользователя" error={fields.username} hint="От 3 до 64 символов">
            <TextInput value={username} onUpdate={setUsername} autoFocus />
          </Field>
          <Field label="Пароль" error={fields.password} hint="Минимум 12 символов">
            <TextInput value={password} onUpdate={setPassword} type="password" />
          </Field>
          <Field label="Роль" error={fields.role}>
            <Select
              value={[role]}
              onUpdate={(value) => setRole((value[0] as Role) ?? 'viewer')}
              options={[
                { value: 'admin', content: 'Администратор' },
                { value: 'viewer', content: 'Наблюдатель' },
              ]}
            />
          </Field>
          {error && <Alert theme="danger" message={error} />}
        </div>
      </Dialog.Body>
      <Dialog.Footer
        onClickButtonCancel={onClose}
        onClickButtonApply={() => void save()}
        textButtonCancel="Отмена"
        textButtonApply="Создать"
        propsButtonApply={{ view: 'action', loading: saving, disabled: !username.trim() || !password }}
      />
    </Dialog>
  );
}

function ResetPasswordDialog({ user, onClose, onSaved }: { user: User; onClose: () => void; onSaved: () => void }) {
  const [password, setPassword] = useState('');
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const save = async () => {
    setSaving(true);
    setError(null);
    setFields({});
    try {
      await api.post(`/api/users/${user.id}/password`, { password });
      notifySuccess('Пароль обновлён, сессии пользователя завершены');
      onSaved();
    } catch (err) {
      if (err instanceof ApiError) {
        setFields(err.fields ?? {});
        setError(err.message);
      } else {
        setError('Не удалось обновить пароль');
      }
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog open onOpenChange={(value) => !value && onClose()} maxWidth="s">
      <Dialog.Header caption={`Новый пароль для ${user.username}`} />
      <Dialog.Body>
        <div className="form">
          <Field label="Пароль" error={fields.password} hint="Минимум 12 символов">
            <TextInput value={password} onUpdate={setPassword} type="password" autoFocus />
          </Field>
          {error && <Alert theme="danger" message={error} />}
        </div>
      </Dialog.Body>
      <Dialog.Footer
        onClickButtonCancel={onClose}
        onClickButtonApply={() => void save()}
        textButtonCancel="Отмена"
        textButtonApply="Сохранить"
        propsButtonApply={{ view: 'action', loading: saving, disabled: !password }}
      />
    </Dialog>
  );
}

function SessionsDialog({ user, onClose }: { user: User; onClose: () => void }) {
  const sessionsQuery = useQuery({
    queryKey: ['user-sessions', user.id],
    queryFn: () => api.get<{ sessions: SessionInfo[] | null }>(`/api/users/${user.id}/sessions`),
  });
  const sessions = sessionsQuery.data?.sessions ?? [];

  const columns: Column<SessionInfo>[] = [
    {
      key: 'ip',
      title: 'IP',
      render: (row) => (
        <span>
          {row.ip || '—'} {row.current && <Label theme="info" size="s">текущая</Label>}
        </span>
      ),
    },
    { key: 'user_agent', title: 'Устройство', hideOnMobile: true, render: (row) => row.user_agent || '—' },
    { key: 'last_seen', title: 'Активность', hideOnMobile: true, render: (row) => formatDateTime(row.last_seen_at ?? row.created_at) },
    { key: 'expires', title: 'Истекает', hideOnMobile: true, render: (row) => formatDateTime(row.expires_at) },
  ];

  return (
    <Dialog open onOpenChange={(value) => !value && onClose()} maxWidth="l">
      <Dialog.Header caption={`Сессии ${user.username}`} />
      <Dialog.Body>
        {sessionsQuery.isLoading && <LoadingBlock text="Загрузка сессий…" />}
        {sessionsQuery.isError && <ErrorBlock error={sessionsQuery.error} onRetry={() => void sessionsQuery.refetch()} />}
        {sessionsQuery.data && (
          <DataTable
            columns={columns}
            rows={sessions}
            rowKey={(row) => row.id}
            caption="Активные сессии пользователя"
            empty={<EmptyBlock title="Активных сессий нет" />}
          />
        )}
      </Dialog.Body>
      <Dialog.Footer onClickButtonCancel={onClose} textButtonCancel="Закрыть" />
    </Dialog>
  );
}
