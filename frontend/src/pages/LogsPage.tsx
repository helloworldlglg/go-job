import { Card, Table, Tag, Typography } from 'antd';
import { useQuery } from '@tanstack/react-query';
import { listLogs } from '../api/admin';

export function LogsPage() {
  const { data = [] } = useQuery({ queryKey: ['logs'], queryFn: listLogs });
  return (
    <>
      <Typography.Title level={3}>调度日志</Typography.Title>
      <Card>
        <Table rowKey="id" dataSource={data} columns={[
          { title: '日志 ID', dataIndex: 'id', width: 96 },
          { title: '任务 ID', dataIndex: 'jobId', width: 96 },
          { title: '执行器地址', dataIndex: 'executorAddress' },
          { title: 'Handler', dataIndex: 'executorHandler' },
          { title: '触发结果', dataIndex: 'triggerCode', render: (code: number) => code === 200 ? <Tag color="green">成功</Tag> : <Tag>待触发</Tag> },
          { title: '执行结果', dataIndex: 'handleCode', render: (code: number) => code === 200 ? <Tag color="green">成功</Tag> : <Tag>待回调</Tag> },
          { title: '触发时间', dataIndex: 'triggerTime' }
        ]} />
      </Card>
    </>
  );
}
