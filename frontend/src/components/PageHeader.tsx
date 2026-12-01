import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';

export type Crumb = { label: string; to?: string };

type Props = {
  title: string;
  description?: ReactNode;
  crumbs?: Crumb[];
  actions?: ReactNode;
};

export function PageHeader({ title, description, crumbs, actions }: Props) {
  return (
    <div className="page-header">
      {crumbs && crumbs.length > 0 && (
        <nav className="breadcrumbs" aria-label="Хлебные крошки">
          {crumbs.map((crumb, index) => (
            <span key={`${crumb.label}-${index}`} className="breadcrumbs__item">
              {index > 0 && <span className="breadcrumbs__sep" aria-hidden="true">/</span>}
              {crumb.to ? <Link to={crumb.to}>{crumb.label}</Link> : <span aria-current="page">{crumb.label}</span>}
            </span>
          ))}
        </nav>
      )}
      <div className="page-header__row">
        <div className="page-header__text">
          <h1 className="page-header__title">{title}</h1>
          {description && <div className="page-header__description">{description}</div>}
        </div>
        {actions && <div className="page-header__actions">{actions}</div>}
      </div>
    </div>
  );
}
