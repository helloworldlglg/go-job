import { Button, Card, Drawer, Table, Tag, Typography } from 'antd';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { getRollingLog, listLogs } from '../api/admin';

export function LogsPage() {
  const [selectedLogId, setSelectedLogId] = useState<number>();
  const { data = [] } = useQuery({ queryKey: ['logs'], queryFn: listLogs });
  const rollingLog = useQuery({
    queryKey: ['rolling-log', selectedLogId],
    queryFn: () => getRollingLog(selectedLogId!),
    enabled: selectedLogId !== undefined
  });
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
          { title: '触发时间', dataIndex: 'triggerTime' },
          { title: '操作', render: (_, record) => <Button type="link" onClick={() => setSelectedLogId(record.id)}>查看日志</Button> }
        ]} />
      </Card>
      <Drawer
        title={`Rolling Log #${selectedLogId ?? ''}`}
        open={selectedLogId !== undefined}
        onClose={() => setSelectedLogId(undefined)}
        width={720}
      >
        <pre className="log-viewer">
          {rollingLog.isLoading ? '加载中...' : rollingLog.data?.content ?? '暂无日志内容'}
        </pre>
      </Drawer>
    </>
  );
}
