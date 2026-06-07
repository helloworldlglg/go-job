import { Empty } from 'antd';

export function buildEmptyTableLocale(description: string) {
  return {
    emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={description} />
  };
}
