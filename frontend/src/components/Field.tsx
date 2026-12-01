import type { ReactNode } from 'react';
import { Tooltip } from '@gravity-ui/uikit';

type Props = {
  label: string;
  hint?: ReactNode;
  error?: string;
  children: ReactNode;
  htmlFor?: string;
};

export function Field({ label, hint, error, children, htmlFor }: Props) {
  return (
    <div className={`field${error ? ' field_invalid' : ''}`}>
      <div className="field__label">
        <label htmlFor={htmlFor}>{label}</label>
        {hint && (
          <Tooltip content={hint} placement="top">
            <button type="button" className="field__help" aria-label={`Подсказка: ${label}`}>
              ?
            </button>
          </Tooltip>
        )}
      </div>
      {children}
      {error && (
        <div className="field__error" role="alert">
          {error}
        </div>
      )}
    </div>
  );
}
