import { useMemo, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Alert, Button, Card, Checkbox, Dialog, Label, Select, Switch, TextInput } from '@gravity-ui/uikit';
import { api, ApiError, downloadFile } from '../api/client';
import type {
  ConfigApplyResult,
  ConfigGroup,
  ConfigHistoryEntry,
  ConfigHistoryResponse,
  ConfigParam,
  ConfigResponse,
} from '../api/types';
import { useAuth } from '../auth/AuthContext';
import { PageHeader } from '../components/PageHeader';
import { LoadingBlock, ErrorBlock, EmptyBlock } from '../components/States';
import { SourceBadge } from '../components/Badges';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { formatDateTime } from '../lib/format';
import { notifyError, notifySuccess } from '../lib/toaster';

type EditValue = string | boolean;

export function TelemtConfigPage() {
  const { isAdmin } = useAuth();
  const queryClient = useQueryClient();
  const [edits, setEdits] = useState<Record<string, EditValue>>({});
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [search, setSearch] = useState('');
  const [groupFilter, setGroupFilter] = useState('all');
  const [showAdvanced, setShowAdvanced] = useState(false);
  const [onlyChanged, setOnlyChanged] = useState(false);
  const [saving, setSaving] = useState(false);
  const [confirm, setConfirm] = useState<{ title: string; description: string; paths: string[]; action: () => Promise<void> } | null>(null);
  const [confirmLoading, setConfirmLoading] = useState(false);
  const [importOpen, setImportOpen] = useState(false);

  const configQuery = useQuery({
    queryKey: ['telemt-config'],
    queryFn: () => api.get<ConfigResponse>('/api/telemt/config'),
  });
  const historyQuery = useQuery({
    queryKey: ['telemt-config-history'],
    queryFn: () => api.get<ConfigHistoryResponse>('/api/telemt/config/history?page=1&page_size=20'),
  });

  const config = configQuery.data;
  const groups = config?.groups ?? [];
  const allParams = useMemo(() => groups.flatMap((group) => group.params), [groups]);
  const paramByKey = useMemo(() => new Map(allParams.map((param) => [param.key, param])), [allParams]);
  const dirtyKeys = Object.keys(edits);
  const dirtyCount = dirtyKeys.length;

  const filteredRows = useMemo(() => {
    const term = search.trim().toLowerCase();
    return groups
      .filter((group) => groupFilter === 'all' || group.id === groupFilter)
      .flatMap((group) =>
        group.params
          .filter((param) => {
            if (!showAdvanced && param.advanced && !edits[param.key]) return false;
            if (onlyChanged && edits[param.key] === undefined) return false;
            if (!term) return true;
            return (
              param.key.toLowerCase().includes(term) ||
              param.label_ru.toLowerCase().includes(term) ||
              param.description_ru.toLowerCase().includes(term)
            );
          })
          .map((param) => ({ group, param })),
      );
  }, [groups, groupFilter, search, showAdvanced, onlyChanged, edits]);

  const setValue = (param: ConfigParam, value: EditValue) => {
    setEdits((prev) => ({ ...prev, [param.key]: value }));
    setFieldErrors((prev) => {
      if (!prev[param.key]) return prev;
      const next = { ...prev };
      delete next[param.key];
      return next;
    });
  };

  const resetEdits = () => {
    setEdits({});
    setFieldErrors({});
  };

  const buildChanges = (): { changes: Record<string, unknown>; errors: Record<string, string> } => {
    const changes: Record<string, unknown> = {};
    const errors: Record<string, string> = {};
    for (const key of dirtyKeys) {
      const param = paramByKey.get(key);
      if (!param) continue;
      const raw = edits[key];
      if (param.type === 'bool') {
        changes[key] = Boolean(raw);
        continue;
      }
      const text = String(raw ?? '');
      if (param.type === 'int') {
        const value = Number(text);
        if (!text.trim() || !Number.isInteger(value)) {
          errors[key] = 'Введите целое число';
          continue;
        }
        changes[key] = value;
      } else if (param.type === 'float') {
        const value = Number(text);
        if (!text.trim() || !Number.isFinite(value)) {
          errors[key] = 'Введите число';
          continue;
        }
        changes[key] = value;
      } else if (param.type === 'array' || param.type === 'map') {
        try {
          changes[key] = JSON.parse(text);
        } catch {
          errors[key] = 'Некорректный JSON';
        }
      } else {
        changes[key] = text;
      }
    }
    return { changes, errors };
  };

  const apply = async (changes: Record<string, unknown>, restartConfirmed: boolean, dangerousConfirmed: boolean) => {
    const result = await api.put<ConfigApplyResult>('/api/telemt/config', {
      changes,
      revision: config?.revision ?? '',
      restart: false,
      restart_confirmed: restartConfirmed,
      dangerous_confirmed: dangerousConfirmed,
    });
    notifySuccess('Конфигурация применена');
    if (result.warnings && result.warnings.length > 0) {
      result.warnings.forEach((warning) => notifyError(warning));
    }
    resetEdits();
    await queryClient.invalidateQueries({ queryKey: ['telemt-config'] });
    await queryClient.invalidateQueries({ queryKey: ['telemt-config-history'] });
    await queryClient.invalidateQueries({ queryKey: ['telemt-status'] });
  };

  const save = async () => {
    const { changes, errors } = buildChanges();
    if (Object.keys(errors).length > 0) {
      setFieldErrors(errors);
      notifyError('Проверьте выделенные поля');
      return;
    }
    if (Object.keys(changes).length === 0) return;
    setSaving(true);
    try {
      await apply(changes, false, false);
    } catch (err) {
      if (err instanceof ApiError && (err.restartRequired || err.dangerousRequired)) {
        const paths = err.paths;
        setConfirm({
          title: err.dangerousRequired ? 'Опасные изменения' : 'Требуется перезапуск',
          description: err.dangerousRequired
            ? 'Среди изменений есть потенциально опасные параметры. Подтвердите применение.'
            : 'Часть параметров применяется только после перезапуска telemt. Продолжить?',
          paths,
          action: async () => {
            await apply(changes, true, true);
          },
        });
      } else if (err instanceof ApiError) {
        setFieldErrors(err.fields ?? {});
        notifyError(err.message);
      } else {
        notifyError('Не удалось применить конфигурацию');
      }
    } finally {
      setSaving(false);
    }
  };

  const rollback = (entry: ConfigHistoryEntry) => {
    setConfirm({
      title: 'Откатить изменения?',
      description: `Будет применена конфигурация из записи №${entry.ID} от ${formatDateTime(entry.TS)}.`,
      paths: [],
      action: async () => {
        try {
          const result = await api.post<ConfigApplyResult>('/api/telemt/config/rollback', { history_id: entry.ID });
          notifySuccess('Изменения откачены');
          result.warnings?.forEach((warning) => notifyError(warning));
        } catch (err) {
          if (err instanceof ApiError && err.restartRequired) {
            const result = await api.post<ConfigApplyResult>('/api/telemt/config/rollback', {
              history_id: entry.ID,
              restart_confirmed: true,
            });
            notifySuccess('Изменения откачены с перезапуском');
            result.warnings?.forEach((warning) => notifyError(warning));
          } else {
            throw err;
          }
        }
        await queryClient.invalidateQueries({ queryKey: ['telemt-config'] });
        await queryClient.invalidateQueries({ queryKey: ['telemt-config-history'] });
      },
    });
  };

  const confirmAction = async () => {
    if (!confirm) return;
    setConfirmLoading(true);
    try {
      await confirm.action();
      setConfirm(null);
    } catch (err) {
      notifyError(err instanceof Error ? err.message : 'Не удалось выполнить действие');
    } finally {
      setConfirmLoading(false);
    }
  };

  return (
    <div className="page">
      <PageHeader
        title="Конфигурация telemt"
        description="Параметры прокси сгруппированы по назначению. Опасные и требующие перезапуска поля отмечены."
        crumbs={[{ label: 'Главная' }, { label: 'Конфигурация' }]}
        actions={
          <div className="page-actions">
            <Button view="outlined" onClick={() => void downloadFile('/api/telemt/config/export')}>
              Экспорт TOML
            </Button>
            {isAdmin && (
              <Button view="outlined" onClick={() => setImportOpen(true)}>
                Импорт TOML
              </Button>
            )}
          </div>
        }
      />

      {configQuery.isLoading && <LoadingBlock text="Загрузка конфигурации…" />}
      {configQuery.isError && <ErrorBlock error={configQuery.error} onRetry={() => void configQuery.refetch()} />}

      {config && (
        <>
          <Card view="filled" padding="l" className="panel">
            <div className="config-meta">
              <div>
                Источник: <SourceBadge source={config.source} />
                {config.revision && <span className="mono config-revision">ревизия {config.revision.slice(0, 12)}</span>}
              </div>
              <div className="config-meta__actions">
                <Checkbox checked={showAdvanced} onUpdate={setShowAdvanced} content="Показать расширенные" />
                <Checkbox checked={onlyChanged} onUpdate={setOnlyChanged} content="Только изменённые" />
              </div>
            </div>
            {config.warnings && config.warnings.length > 0 && (
              <Alert theme="warning" title="Предупреждения" message={config.warnings.join(' · ')} />
            )}
            <div className="filters">
              <TextInput value={search} onUpdate={setSearch} placeholder="Поиск по названию или ключу" hasClear />
              <Select
                value={[groupFilter]}
                onUpdate={(value) => setGroupFilter(value[0] ?? 'all')}
                options={[{ value: 'all', content: 'Все группы' }, ...groups.map((group) => ({ value: group.id, content: group.label }))]}
                width="auto"
              />
            </div>
          </Card>

          {filteredRows.length === 0 && <EmptyBlock title="Параметры не найдены" description="Измените поиск или включите расширенные параметры." />}

          {filteredRows.length > 0 && (
            <Card view="filled" padding="l" className="panel">
              <table className="config-table">
                <thead>
                  <tr>
                    <th>Параметр</th>
                    <th>Значение</th>
                  </tr>
                </thead>
                <tbody>
                  {filteredRows.map(({ group, param }) => (
                    <ConfigTableRow
                      key={param.key}
                      group={group}
                      param={param}
                      edits={edits}
                      errors={fieldErrors}
                      readOnly={!isAdmin}
                      onChange={setValue}
                    />
                  ))}
                </tbody>
              </table>
            </Card>
          )}

          {dirtyCount > 0 && (
            <div className="save-bar" role="region" aria-label="Сохранение конфигурации">
              <span>Изменено параметров: {dirtyCount}</span>
              <Button view="flat" onClick={resetEdits}>
                Отменить
              </Button>
              <Button view="action" loading={saving} onClick={() => void save()}>
                Применить изменения
              </Button>
            </div>
          )}

          <Card view="filled" padding="l" className="panel">
            <h2 className="panel__title">История изменений</h2>
            {historyQuery.isLoading && <LoadingBlock text="Загрузка истории…" />}
            {historyQuery.isError && <ErrorBlock error={historyQuery.error} />}
            {historyQuery.data && (
              <div className="history">
                {(historyQuery.data.history ?? []).length === 0 && <EmptyBlock title="История пуста" />}
                {(historyQuery.data.history ?? []).map((entry) => (
                  <div className="history__row" key={entry.ID}>
                    <div>
                      <div className="history__title">
                        №{entry.ID} · {formatDateTime(entry.TS)} · {entry.Actor}
                      </div>
                      <div className="hint mono">{entry.ChangesJSON}</div>
                    </div>
                    <div className="history__actions">
                      {entry.RestartRequired && <Label theme="warning" size="s">перезапуск</Label>}
                      {!entry.Applied && <Label theme="danger" size="s">не применено</Label>}
                      {isAdmin && (
                        <Button view="flat" size="s" onClick={() => rollback(entry)}>
                          Откатить
                        </Button>
                      )}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </Card>
        </>
      )}

      <ConfirmDialog
        open={confirm !== null}
        title={confirm?.title ?? ''}
        description={
          confirm && confirm.paths.length > 0 ? (
            <span>
              {confirm.description}
              <br />
              <span className="mono">{confirm.paths.join(', ')}</span>
            </span>
          ) : (
            confirm?.description
          )
        }
        loading={confirmLoading}
        confirmLabel="Подтвердить"
        onClose={() => setConfirm(null)}
        onConfirm={() => void confirmAction()}
      />

      {isAdmin && (
        <ImportDialog
          open={importOpen}
          onClose={() => setImportOpen(false)}
          onApplied={() => {
            void queryClient.invalidateQueries({ queryKey: ['telemt-config'] });
            void queryClient.invalidateQueries({ queryKey: ['telemt-config-history'] });
          }}
        />
      )}
    </div>
  );
}

function ConfigTableRow({
  group,
  param,
  edits,
  errors,
  readOnly,
  onChange,
}: {
  group: ConfigGroup;
  param: ConfigParam;
  edits: Record<string, EditValue>;
  errors: Record<string, string>;
  readOnly: boolean;
  onChange: (param: ConfigParam, value: EditValue) => void;
}) {
  const dirty = edits[param.key] !== undefined;
  return (
    <tr className={`config-table__row${dirty ? ' config-table__row_dirty' : ''}`}>
      <td className="config-table__param">
        <div className="config-table__group">{group.label}</div>
        <div className="config-row__title">
          {param.label_ru || param.key}
          {param.requires_restart && <Label theme="warning" size="s">перезапуск</Label>}
          {param.dangerous && <Label theme="danger" size="s">опасно</Label>}
          {param.advanced && <Label theme="unknown" size="s">расширенный</Label>}
        </div>
        <div className="hint">{param.description_ru || param.key}</div>
        <div className="config-row__key mono">{param.key}</div>
      </td>
      <td className="config-table__value">
        <ParamControl param={param} value={edits[param.key]} readOnly={readOnly} onChange={(value) => onChange(param, value)} />
        {dirty && <div className="hint">Было: {formatValue(param.value)}</div>}
        {errors[param.key] && <div className="field__error">{errors[param.key]}</div>}
        {!readOnly && param.editable && !sameValue(currentValue(param, edits[param.key]), param.default) && (
          <div>
            <Button view="flat" size="s" onClick={() => onChange(param, defaultValueFor(param))}>
              Сбросить к значению по умолчанию
            </Button>
          </div>
        )}
      </td>
    </tr>
  );
}

function currentValue(param: ConfigParam, edit: EditValue | undefined): unknown {
  if (edit === undefined) return param.value;
  if (param.type === 'bool') return edit;
  return edit;
}

function defaultValueFor(param: ConfigParam): EditValue {
  if (param.type === 'bool') return Boolean(param.default);
  if (param.type === 'array' || param.type === 'map') return JSON.stringify(param.default ?? (param.type === 'array' ? [] : {}), null, 2);
  return param.default === null || param.default === undefined ? '' : String(param.default);
}

function sameValue(a: unknown, b: unknown): boolean {
  return JSON.stringify(a) === JSON.stringify(b);
}

function formatValue(value: unknown): string {
  if (value === null || value === undefined) return '—';
  if (typeof value === 'object') return JSON.stringify(value);
  return String(value);
}

function ParamControl({
  param,
  value,
  readOnly,
  onChange,
}: {
  param: ConfigParam;
  value: EditValue | undefined;
  readOnly: boolean;
  onChange: (value: EditValue) => void;
}) {
  const current = value !== undefined ? value : param.value;

  if (param.type === 'bool') {
    return <Switch checked={Boolean(current)} onUpdate={(checked) => onChange(checked)} disabled={readOnly || !param.editable} />;
  }

  if (param.type === 'enum' && param.enum) {
    const selected = String(current ?? '');
    return (
      <Select
        value={selected ? [selected] : []}
        onUpdate={(next) => onChange(next[0] ?? '')}
        options={param.enum.map((item) => ({ value: item, content: item }))}
        disabled={readOnly || !param.editable}
        width="max"
      />
    );
  }

  if (param.type === 'array' || param.type === 'map') {
    const text = value !== undefined ? String(value) : JSON.stringify(param.value ?? (param.type === 'array' ? [] : {}), null, 2);
    return (
      <textarea
        className="native-textarea mono"
        rows={Math.min(10, Math.max(3, text.split('\n').length))}
        value={text}
        onChange={(event) => onChange(event.target.value)}
        disabled={readOnly || !param.editable}
      />
    );
  }

  const text = value !== undefined ? String(value) : current === null || current === undefined ? '' : String(current);
  return (
    <div className="config-input">
      <TextInput
        value={text}
        onUpdate={(next) => onChange(next)}
        disabled={readOnly || !param.editable}
        type={param.type === 'int' || param.type === 'float' ? 'number' : 'text'}
      />
      {param.unit && <span className="hint">{param.unit}</span>}
    </div>
  );
}

function ImportDialog({ open, onClose, onApplied }: { open: boolean; onClose: () => void; onApplied: () => void }) {
  const [toml, setToml] = useState('');
  const [apply, setApply] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [restartPaths, setRestartPaths] = useState<string[]>([]);
  const [restartConfirmed, setRestartConfirmed] = useState(false);

  const run = async () => {
    setLoading(true);
    setError(null);
    try {
      const result = await api.post<ConfigApplyResult & { changes?: unknown; paths?: string[]; warnings?: string[] }>('/api/telemt/config/import', {
        toml,
        apply,
        restart_confirmed: restartConfirmed,
      });
      if (!apply) {
        notifySuccess('TOML корректен');
        setRestartPaths(result.paths ?? []);
        result.warnings?.forEach((warning) => notifyError(warning));
      } else {
        notifySuccess('Конфигурация импортирована');
        result.warnings?.forEach((warning) => notifyError(warning));
        onApplied();
        setToml('');
        onClose();
      }
    } catch (err) {
      if (err instanceof ApiError && err.restartRequired) {
        setRestartPaths(err.paths);
        setError('Импорт требует перезапуска telemt. Отметьте подтверждение и повторите.');
      } else if (err instanceof ApiError) {
        setError(err.message);
      } else {
        setError('Не удалось импортировать TOML');
      }
    } finally {
      setLoading(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={(value) => !value && onClose()} maxWidth="l">
      <Dialog.Header caption="Импорт конфигурации TOML" />
      <Dialog.Body>
        <div className="form">
          <p className="hint">Вставьте содержимое telemt.toml. Сначала можно проверить файл без применения.</p>
          <textarea className="native-textarea mono" rows={16} value={toml} onChange={(event) => setToml(event.target.value)} />
          <Checkbox checked={apply} onUpdate={setApply} content="Применить после проверки" />
          {restartPaths.length > 0 && (
            <>
              <Alert theme="warning" message={`Требуется перезапуск: ${restartPaths.join(', ')}`} />
              <Checkbox checked={restartConfirmed} onUpdate={setRestartConfirmed} content="Подтверждаю перезапуск telemt" />
            </>
          )}
          {error && <Alert theme="danger" message={error} />}
        </div>
      </Dialog.Body>
      <Dialog.Footer
        onClickButtonCancel={onClose}
        onClickButtonApply={() => void run()}
        textButtonCancel="Закрыть"
        textButtonApply={apply ? 'Импортировать' : 'Проверить'}
        propsButtonApply={{ view: 'action', loading, disabled: toml.trim() === '' }}
      />
    </Dialog>
  );
}
