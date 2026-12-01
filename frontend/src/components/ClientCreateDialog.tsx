import { useState } from 'react';
import { Button, Dialog, Switch, TextInput } from '@gravity-ui/uikit';
import { api, ApiError } from '../api/client';
import type { Client } from '../api/types';
import { Field } from './Field';
import { formToLimits, limitsToForm, parseTrusted, validateLimitsForm, type LimitsForm } from '../lib/clients';
import { notifySuccess } from '../lib/toaster';
import { toRFC3339 } from '../lib/format';

type Props = {
  open: boolean;
  onClose: () => void;
  onCreated: (client: Client) => void;
};

export function ClientCreateDialog({ open, onClose, onCreated }: Props) {
  const [username, setUsername] = useState('');
  const [note, setNote] = useState('');
  const [adTag, setAdTag] = useState('');
  const [expiresAt, setExpiresAt] = useState('');
  const [enabled, setEnabled] = useState(true);
  const [trusted, setTrusted] = useState('');
  const [limits, setLimits] = useState<LimitsForm>(() => limitsToForm());
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const reset = () => {
    setUsername('');
    setNote('');
    setAdTag('');
    setExpiresAt('');
    setEnabled(true);
    setTrusted('');
    setLimits(limitsToForm());
    setFields({});
    setError(null);
  };

  const close = () => {
    reset();
    onClose();
  };

  const submit = async () => {
    setError(null);
    const limitErrors = validateLimitsForm(limits);
    if (Object.keys(limitErrors).length > 0) {
      setFields(limitErrors);
      return;
    }
    setSaving(true);
    try {
      const created = await api.post<Client>('/api/clients', {
        username: username.trim(),
        note,
        ad_tag: adTag.trim() || undefined,
        expires_at: toRFC3339(expiresAt),
        enabled,
        trusted: parseTrusted(trusted),
        limits: formToLimits(limits),
      });
      notifySuccess(`Клиент «${created.username}» создан`);
      onCreated(created);
      reset();
      onClose();
    } catch (err) {
      if (err instanceof ApiError) {
        setFields(err.fields ?? {});
        setError(err.message);
      } else {
        setError('Не удалось создать клиента');
      }
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={(value) => !value && close()} maxWidth="m">
      <Dialog.Header caption="Новый клиент" />
      <Dialog.Body>
        <div className="form">
          <Field label="Имя клиента" error={fields.username} hint="1–64 символа: латиница, цифры, _ . -">
            <TextInput value={username} onUpdate={setUsername} autoFocus placeholder="client_01" />
          </Field>
          <Field label="Заметка">
            <TextInput value={note} onUpdate={setNote} placeholder="Например, Иван / офис" />
          </Field>
          <Field label="AD tag" error={fields.ad_tag} hint="Необязательно, 32 hex-символа">
            <TextInput value={adTag} onUpdate={setAdTag} placeholder="32 hex" />
          </Field>
          <Field label="Истекает" error={fields.expires_at} hint="Пусто — бессрочно">
            <input
              type="datetime-local"
              className="native-input"
              value={expiresAt}
              onChange={(event) => setExpiresAt(event.target.value)}
            />
          </Field>
          <Field label="Разрешённые IP/CIDR" error={fields.trusted} hint="Через запятую или с новой строки. Пусто — без ограничений.">
            <textarea className="native-textarea" value={trusted} onChange={(event) => setTrusted(event.target.value)} rows={2} />
          </Field>
          <div className="field">
            <div className="field__label">Лимиты</div>
            <div className="grid-2">
              <Field label="TCP-соединений" error={fields.max_tcp_conns}>
                <TextInput value={limits.max_tcp_conns} onUpdate={(value) => setLimits({ ...limits, max_tcp_conns: value })} />
              </Field>
              <Field label="Уникальных IP" error={fields.max_unique_ips}>
                <TextInput value={limits.max_unique_ips} onUpdate={(value) => setLimits({ ...limits, max_unique_ips: value })} />
              </Field>
              <Field label="Квота, байт" error={fields.data_quota_bytes}>
                <TextInput value={limits.data_quota_bytes} onUpdate={(value) => setLimits({ ...limits, data_quota_bytes: value })} />
              </Field>
              <Field label="Скорость ↑, бит/с" error={fields.rate_limit_up_bps}>
                <TextInput value={limits.rate_limit_up_bps} onUpdate={(value) => setLimits({ ...limits, rate_limit_up_bps: value })} />
              </Field>
              <Field label="Скорость ↓, бит/с" error={fields.rate_limit_down_bps}>
                <TextInput value={limits.rate_limit_down_bps} onUpdate={(value) => setLimits({ ...limits, rate_limit_down_bps: value })} />
              </Field>
            </div>
          </div>
          <div className="switch-row">
            <Switch checked={enabled} onUpdate={setEnabled} content="Клиент активен" />
          </div>
          {error && <div className="form-error" role="alert">{error}</div>}
        </div>
      </Dialog.Body>
      <Dialog.Footer
        onClickButtonCancel={close}
        onClickButtonApply={() => void submit()}
        textButtonCancel="Отмена"
        textButtonApply="Создать"
        propsButtonApply={{ view: 'action', loading: saving }}
      />
    </Dialog>
  );
}

export function CreateClientButton({ onCreated }: { onCreated: (client: Client) => void }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button view="action" onClick={() => setOpen(true)}>
        Создать клиента
      </Button>
      <ClientCreateDialog open={open} onClose={() => setOpen(false)} onCreated={onCreated} />
    </>
  );
}
