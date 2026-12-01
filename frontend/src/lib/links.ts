export function buildProxyLink(host: string, port: number, secret: string): string {
  if (!host || !secret) return '';
  const normalized = host.trim().replace(/^\[|\]$/g, '');
  const formatted = normalized.includes(':') ? `[${normalized}]` : normalized;
  return `tg://proxy?server=${formatted}&port=${port}&secret=${secret}`;
}

export function displayHostPort(host: string, port: number): string {
  if (!host) return '—';
  const normalized = host.trim().replace(/^\[|\]$/g, '');
  return normalized.includes(':') ? `[${normalized}]:${port}` : `${normalized}:${port}`;
}

export function sourceLabel(source: string): string {
  switch (source) {
    case 'ui':
      return 'UI';
    case 'env':
      return 'env';
    case 'telemt':
      return 'telemt';
    case 'auto':
      return 'автоопределено';
    default:
      return source || '—';
  }
}
