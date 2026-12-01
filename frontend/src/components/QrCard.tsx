import { QRCodeSVG } from 'qrcode.react';
import { Text } from '@gravity-ui/uikit';
import { CopyButton } from './CopyButton';

type Props = {
  link: string;
  size?: number;
  emptyText?: string;
};

export function QrCard({ link, size = 192, emptyText = 'Ссылка появится после настройки адреса и секрета' }: Props) {
  if (!link) {
    return <div className="qr-card qr-card_empty">{emptyText}</div>;
  }
  return (
    <div className="qr-card">
      <div className="qr-card__code" aria-label="QR-код ссылки прокси">
        <QRCodeSVG value={link} size={size} level="M" marginSize={2} />
      </div>
      <Text variant="caption-2" color="secondary" className="qr-card__link" as="code">
        {link}
      </Text>
      <CopyButton text={link} label="Скопировать ссылку" size="s" />
    </div>
  );
}
