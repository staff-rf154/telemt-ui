import { Label } from '@gravity-ui/uikit';

export function EnabledBadge({ enabled }: { enabled: boolean }) {
  return (
    <Label theme={enabled ? 'success' : 'danger'} size="s">
      {enabled ? 'Активен' : 'Отключён'}
    </Label>
  );
}

export function SourceBadge({ source }: { source: string }) {
  const labels: Record<string, string> = {
    ui: 'UI',
    env: 'env',
    telemt: 'telemt',
    auto: 'авто',
    api: 'telemt',
    file: 'файл',
    db: 'БД',
    default: 'по умолчанию',
    template: 'шаблон',
  };
  const theme = source === 'ui' ? 'info' : source === 'default' ? 'unknown' : 'normal';
  return (
    <Label theme={theme} size="s">
      {labels[source] ?? source}
    </Label>
  );
}
