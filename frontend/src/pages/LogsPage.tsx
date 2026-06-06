import { Button, Card, Drawer, Space, Table, Tag, Typography } from 'antd';
import { useMutation, useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { getRollingLog, listLogs, type RollingLog } from '../api/admin';

export function LogsPage() {
  const [selectedLogId, setSelectedLogId] = useState<number>();
  const [logChunks, setLogChunks] = useState<RollingLog[]>([]);
  const { data = [] } = useQuery({ queryKey: ['logs'], queryFn: listLogs });
  const rollingLog = useMutation({
    mutationFn: ({ id, fromLineNum }: { id: number; fromLineNum: number }) => getRollingLog(id, fromLineNum),
    onSuccess: (chunk) => setLogChunks((current) => [...current, chunk])
  });
  const latestChunk = logChunks.at(-1);
  const logContent = logChunks
    .map((chunk) => chunk.content)
    .filter(Boolean)
    .join('\n');
  const openLog = (id: number) => {
    setSelectedLogId(id);
    setLogChunks([]);
    rollingLog.mutate({ id, fromLineNum: 1 });
  };
  const loadNextChunk = () => {
    if (selectedLogId === undefined || rollingLog.isPending || latestChunk?.end) {
      return;
    }
    rollingLog.mutate({ id: selectedLogId, fromLineNum: (latestChunk?.toLineNum ?? 0) + 1 });
  };
  const closeLog = () => {
    setSelectedLogId(undefined);
    setLogChunks([]);
    rollingLog.reset();
  };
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
          { title: '操作', render: (_, record) => <Button type="link" onClick={() => openLog(record.id)}>查看日志</Button> }
        ]} />
      </Card>
      <Drawer
        title={`Rolling Log #${selectedLogId ?? ''}`}
        open={selectedLogId !== undefined}
        onClose={closeLog}
        width={720}
        extra={
          <Space>
            <Typography.Text type="secondary">
              {latestChunk ? `${latestChunk.fromLineNum}-${latestChunk.toLineNum}` : '1-0'}
            </Typography.Text>
            <Button onClick={loadNextChunk} loading={rollingLog.isPending} disabled={!latestChunk || latestChunk.end}>
              加载更多
            </Button>
          </Space>
        }
      >
        <pre className="log-viewer">
          {rollingLog.isPending && logChunks.length === 0 ? '加载中...' : logContent || '暂无日志内容'}
        </pre>
      </Drawer>
    </>
  );
}
