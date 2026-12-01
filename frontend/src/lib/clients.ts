import type { ClientLimits } from '../api/types';

export type LimitsForm = {
  max_tcp_conns: string;
  max_unique_ips: string;
  data_quota_bytes: string;
  rate_limit_up_bps: string;
  rate_limit_down_bps: string;
};

export function emptyLimits(): ClientLimits {
  return {
    max_tcp_conns: null,
    max_unique_ips: null,
    data_quota_bytes: null,
    rate_limit_up_bps: null,
    rate_limit_down_bps: null,
  };
}

export function limitsToForm(limits?: ClientLimits): LimitsForm {
  return {
    max_tcp_conns: limits?.max_tcp_conns?.toString() ?? '',
    max_unique_ips: limits?.max_unique_ips?.toString() ?? '',
    data_quota_bytes: limits?.data_quota_bytes?.toString() ?? '',
    rate_limit_up_bps: limits?.rate_limit_up_bps?.toString() ?? '',
    rate_limit_down_bps: limits?.rate_limit_down_bps?.toString() ?? '',
  };
}

export function formToLimits(form: LimitsForm): ClientLimits {
  const parse = (value: string): number | null => {
    const trimmed = value.trim();
    if (!trimmed) return null;
    const n = Number(trimmed);
    return Number.isFinite(n) && n >= 0 ? Math.trunc(n) : null;
  };
  return {
    max_tcp_conns: parse(form.max_tcp_conns),
    max_unique_ips: parse(form.max_unique_ips),
    data_quota_bytes: parse(form.data_quota_bytes),
    rate_limit_up_bps: parse(form.rate_limit_up_bps),
    rate_limit_down_bps: parse(form.rate_limit_down_bps),
  };
}

export function parseTrusted(text: string): string[] {
  return text
    .split(/[\n,;\s]+/)
    .map((item) => item.trim())
    .filter(Boolean);
}

export function validateLimitsForm(form: LimitsForm): Record<string, string> {
  const fields: Record<string, string> = {};
  for (const [key, value] of Object.entries(form)) {
    if (!value.trim()) continue;
    const n = Number(value);
    if (!Number.isFinite(n) || n < 0) {
      fields[key] = 'Введите неотрицательное число';
    }
  }
  return fields;
}
