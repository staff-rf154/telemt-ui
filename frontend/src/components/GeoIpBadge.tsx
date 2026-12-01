import { Tooltip } from '@gravity-ui/uikit';
import { countryFlag, countryLabel } from '../lib/format';

type Props = {
  countryCode?: string;
  countryName?: string;
  operator?: string;
  ip?: string;
};

export function GeoIpBadge({ countryCode, countryName, operator, ip }: Props) {
  if (!countryCode) {
    return (
      <span className="geo-badge geo-badge_empty" aria-label="Геоданные отсутствуют">
        —
      </span>
    );
  }
  const flag = countryFlag(countryCode);
  const label = countryLabel(countryCode, countryName);
  const tooltip = [ip, label, operator].filter(Boolean).join(' · ');
  return (
    <Tooltip content={tooltip || label} placement="top">
      <span className="geo-badge" tabIndex={0} aria-label={tooltip || label}>
        {flag && <span aria-hidden="true">{flag}</span>}
        <span className="geo-badge__code">{countryCode === 'local' ? 'LOCAL' : countryCode}</span>
        {operator && <span className="geo-badge__operator">{operator}</span>}
      </span>
    </Tooltip>
  );
}
