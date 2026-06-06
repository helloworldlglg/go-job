import { DeleteOutlined, StopOutlined } from '@ant-design/icons';
import { Button, Card, Drawer, Form, InputNumber, Popconfirm, Select, Space, Table, Tag, Typography, message } from 'antd';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { clearLogs, getRollingLog, killLog, listLogs, type RollingLog } from '../api/admin';

export function LogsPage() {
  const [form] = Form.useForm();
  const queryClient = useQueryClient();
  const [selectedLogId, setSelectedLogId] = useState<number>();
  const [logChunks, setLogChunks] = useState<RollingLog[]>([]);
  const { data = [] } = useQuery({ queryKey: ['logs'], queryFn: listLogs });
  const rollingLog = useMutation({
    mutationFn: ({ id, fromLineNum }: { id: number; fromLineNum: number }) => getRollingLog(id, fromLineNum),
    onSuccess: (chunk) => setLogChunks((current) => [...current, chunk])
  });
  const killMutation = useMutation({
    mutationFn: killLog,
    onSuccess: () => {
      message.success('已终止');
      queryClient.invalidateQueries({ queryKey: ['logs'] });
    }
  });
  const clearMutation = useMutation({
    mutationFn: clearLogs,
    onSuccess: () => {
      message.success('已清理');
      queryClient.invalidateQueries({ queryKey: ['logs'] });
    }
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
  const submitClear = async () => {
    const values = await form.validateFields();
    clearMutation.mutate({
      jobGroup: values.jobGroup ?? 0,
      jobId: values.jobId ?? 0,
      type: values.type
    });
  };
  return (
    <>
      <Typography.Title level={3}>调度日志</Typography.Title>
      <Card>
        <Form form={form} layout="inline" initialValues={{ jobGroup: 0, jobId: 0, type: 9 }} onFinish={submitClear} className="table-toolbar">
          <Form.Item label="执行器 ID" name="jobGroup">
            <InputNumber min={0} />
          </Form.Item>
          <Form.Item label="任务 ID" name="jobId">
            <InputNumber min={0} />
          </Form.Item>
          <Form.Item label="清理类型" name="type" rules={[{ required: true }]}>
            <Select
              style={{ width: 180 }}
              options={[
                { value: 1, label: '一个月之前' },
                { value: 2, label: '三个月之前' },
                { value: 3, label: '六个月之前' },
                { value: 4, label: '一年之前' },
                { value: 5, label: '保留最近 1000 条' },
                { value: 6, label: '保留最近 10000 条' },
                { value: 7, label: '保留最近 30000 条' },
                { value: 8, label: '保留最近 100000 条' },
                { value: 9, label: '全部日志' }
              ]}
            />
          </Form.Item>
          <Form.Item>
            <Button icon={<DeleteOutlined />} danger htmlType="submit" loading={clearMutation.isPending}>
              清理日志
            </Button>
          </Form.Item>
        </Form>
        <Table rowKey="id" dataSource={data} columns={[
          { title: '日志 ID', dataIndex: 'id', width: 96 },
          { title: '任务 ID', dataIndex: 'jobId', width: 96 },
          { title: '执行器地址', dataIndex: 'executorAddress' },
          { title: 'Handler', dataIndex: 'executorHandler' },
          { title: '触发结果', dataIndex: 'triggerCode', render: (code: number) => code === 200 ? <Tag color="green">成功</Tag> : <Tag>待触发</Tag> },
          { title: '执行结果', dataIndex: 'handleCode', render: (code: number) => code === 200 ? <Tag color="green">成功</Tag> : <Tag>待回调</Tag> },
          { title: '触发时间', dataIndex: 'triggerTime' },
          {
            title: '操作',
            render: (_, record) => (
              <Space>
                <Button type="link" onClick={() => openLog(record.id)}>查看日志</Button>
                <Popconfirm
                  title="终止日志"
                  okText="终止"
                  cancelText="取消"
                  okButtonProps={{ 'aria-label': `确认终止 ${record.id}` }}
                  onConfirm={() => killMutation.mutate(record.id)}
                >
                  <Button
                    type="link"
                    danger
                    icon={<StopOutlined />}
                    disabled={record.triggerCode !== 200 || record.handleCode !== 0}
                    loading={killMutation.isPending}
                  >
                    终止
                  </Button>
                </Popconfirm>
              </Space>
            )
          }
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
