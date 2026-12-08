import type { ReactNode } from 'react';

export type Column<T> = {
  key: string;
  title: ReactNode;
  render: (row: T) => ReactNode;
  className?: string;
  hideOnMobile?: boolean;
  mobileLabel?: string;
  align?: 'left' | 'right' | 'center';
};

type Props<T> = {
  columns: Column<T>[];
  rows: T[];
  rowKey: (row: T) => string;
  empty?: ReactNode;
  caption?: string;
  loading?: boolean;
};

export function DataTable<T>({ columns, rows, rowKey, empty, caption, loading }: Props<T>) {
  if (loading) {
    return <div className="table-loading">Загрузка таблицы…</div>;
  }
  if (rows.length === 0) {
    return <div className="table-empty">{empty ?? 'Нет данных'}</div>;
  }
  return (
    <div className="table-wrap">
      <table className="data-table">
        {caption && <caption className="visually-hidden">{caption}</caption>}
        <thead>
          <tr>
            {columns.map((column) => (
              <th
                key={column.key}
                scope="col"
                className={[column.align ? `align-${column.align}` : '', column.hideOnMobile ? 'hide-sm' : '', column.className ?? '']
                  .filter(Boolean)
                  .join(' ')}
              >
                {column.title}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={rowKey(row)}>
              {columns.map((column) => (
                <td
                  key={column.key}
                  data-label={
                    column.mobileLabel ?? (typeof column.title === 'string' && column.title.trim() ? column.title : undefined)
                  }
                  className={[column.align ? `align-${column.align}` : '', column.hideOnMobile ? 'hide-sm' : '', column.className ?? '']
                    .filter(Boolean)
                    .join(' ')}
                >
                  {column.render(row)}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
