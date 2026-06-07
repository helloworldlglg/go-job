import { Alert, Empty, Result, Spin } from 'antd';
import type { ReactNode } from 'react';

type AsyncStateProps = {
  loading?: boolean;
  error?: string | null;
  empty?: boolean;
  emptyDescription: ReactNode;
  children: ReactNode;
};

export function AsyncState({ loading, error, empty, emptyDescription, children }: AsyncStateProps) {
  if (loading) {
    return <Result status="info" icon={<Spin size="large" />} subTitle={emptyDescription} />;
  }
  if (error) {
    return <Alert type="error" showIcon message={error} />;
  }
  if (empty) {
    return <Empty description={emptyDescription} />;
  }
  return <>{children}</>;
}
