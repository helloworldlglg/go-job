import { Breadcrumb, Space, Typography } from 'antd';
import type { ReactNode } from 'react';

type PageHeaderProps = {
  title: ReactNode;
  extra?: ReactNode;
  breadcrumbs?: Array<{
    key: string;
    title: ReactNode;
  }>;
};

export function PageHeader({ title, extra, breadcrumbs }: PageHeaderProps) {
  return (
    <div className="page-header">
      {breadcrumbs && breadcrumbs.length > 0 ? <Breadcrumb items={breadcrumbs} /> : null}
      <div className="page-title">
        <Typography.Title level={3}>{title}</Typography.Title>
        {extra ? <Space>{extra}</Space> : null}
      </div>
    </div>
  );
}
