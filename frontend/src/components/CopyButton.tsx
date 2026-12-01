import { Button } from '@gravity-ui/uikit';
import { Copy } from '@gravity-ui/icons';
import { notifyError, notifySuccess } from '../lib/toaster';

export async function copyText(text: string, successMessage = 'Скопировано') {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
    } else {
      const area = document.createElement('textarea');
      area.value = text;
      area.style.position = 'fixed';
      area.style.opacity = '0';
      document.body.appendChild(area);
      area.select();
      document.execCommand('copy');
      area.remove();
    }
    notifySuccess(successMessage);
  } catch {
    notifyError('Не удалось скопировать в буфер обмена');
  }
}

export function CopyButton({ text, label = 'Скопировать', size = 'm' }: { text: string; label?: string; size?: 's' | 'm' | 'l' }) {
  return (
    <Button view="outlined" size={size} onClick={() => void copyText(text)} disabled={!text}>
      <Button.Icon>
        <Copy />
      </Button.Icon>
      {label}
    </Button>
  );
}
