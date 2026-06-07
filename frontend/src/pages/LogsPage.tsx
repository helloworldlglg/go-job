import { DeleteOutlined, StopOutlined } from '@ant-design/icons';
import { Button, Card, Drawer, Form, Input, InputNumber, Popconfirm, Select, Space, Switch, Table, Tag, Typography, message } from 'antd';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { clearLogs, getLog, getRollingLog, killLog, listLogs, streamRollingLog, type JobLog, type LogListFilters, type RollingLog } from '../api/admin';
import { getErrorMessage } from '../lib/api-error';

type LogSearchForm = Omit<LogListFilters, 'filterTime'> & {
  triggerStart?: string;
  triggerEnd?: string;
};

export function toLogListFilters(values: LogSearchForm): LogListFilters {
  const { triggerStart, triggerEnd, ...filters } = values;
  if (triggerStart && triggerEnd) {
    return {
      ...filters,
      filterTime: `${triggerStart} - ${triggerEnd}`
    };
  }
  return filters;
}

function renderLogStatus(triggerCode: number, handleCode: number) {
  if (triggerCode !== 200) {
    return <Tag>待触发</Tag>;
  }
  if (handleCode === 200) {
    return <Tag color="green">成功</Tag>;
  }
  if (handleCode > 0) {
    return <Tag color="red">失败</Tag>;
  }
  return <Tag color="processing">运行中</Tag>;
}

function isLogFinished(log?: Pick<JobLog, 'triggerCode' | 'handleCode'>) {
  if (!log) {
    return false;
  }
  return log.triggerCode !== 200 || log.handleCode !== 0;
}

export function LogsPage() {
  const [clearForm] = Form.useForm();
  const [searchForm] = Form.useForm<LogSearchForm>();
  const queryClient = useQueryClient();
  const [filters, setFilters] = useState<LogListFilters>({});
  const [selectedLogId, setSelectedLogId] = useState<number>();
  const [selectedLog, setSelectedLog] = useState<JobLog>();
  const [logChunks, setLogChunks] = useState<RollingLog[]>([]);
  const [followLive, setFollowLive] = useState(false);
  const eventSourceRef = useRef<EventSource>();
  const { data = [] } = useQuery({ queryKey: ['logs', filters], queryFn: () => listLogs(filters) });
  const openLogMutation = useMutation({
    mutationFn: async (id: number) => {
      const detail = await getLog(id);
      const firstChunk = await getRollingLog(id, 1);
      return { detail, firstChunk };
    },
    onSuccess: ({ detail, firstChunk }, id) => {
      setSelectedLogId(id);
      setSelectedLog(detail);
      setLogChunks([firstChunk]);
      setFollowLive(false);
    },
    onError: (error) => {
      setSelectedLogId(undefined);
      setSelectedLog(undefined);
      setLogChunks([]);
      message.error(getErrorMessage(error, '加载日志详情失败'));
    }
  });
  const rollingLog = useMutation({
    mutationFn: ({ id, fromLineNum }: { id: number; fromLineNum: number }) => getRollingLog(id, fromLineNum),
    onSuccess: (chunk) => setLogChunks((current) => [...current, chunk]),
    onError: (error) => message.error(getErrorMessage(error, '加载日志失败'))
  });
  const killMutation = useMutation({
    mutationFn: killLog,
    onSuccess: () => {
      message.success('已终止');
      queryClient.invalidateQueries({ queryKey: ['logs'] });
      queryClient.invalidateQueries({ queryKey: ['reports'] });
    },
    onError: (error) => message.error(getErrorMessage(error, '终止日志失败'))
  });
  const clearMutation = useMutation({
    mutationFn: clearLogs,
    onSuccess: () => {
      message.success('已清理');
      queryClient.invalidateQueries({ queryKey: ['logs'] });
      queryClient.invalidateQueries({ queryKey: ['reports'] });
    },
    onError: (error) => message.error(getErrorMessage(error, '清理日志失败'))
  });
  const latestChunk = logChunks.at(-1);
  const logContent = logChunks
    .map((chunk) => chunk.content)
    .filter(Boolean)
    .join('\n');
  const openLog = (id: number) => {
    eventSourceRef.current?.close();
    eventSourceRef.current = undefined;
    setSelectedLogId(id);
    setSelectedLog(undefined);
    setLogChunks([]);
    rollingLog.reset();
    openLogMutation.mutate(id);
  };
  const loadNextChunk = () => {
    if (selectedLogId === undefined || rollingLog.isPending || openLogMutation.isPending || latestChunk?.end) {
      return;
    }
    rollingLog.mutate({ id: selectedLogId, fromLineNum: (latestChunk?.toLineNum ?? 0) + 1 });
  };
  const closeLog = () => {
    eventSourceRef.current?.close();
    eventSourceRef.current = undefined;
    setSelectedLogId(undefined);
    setSelectedLog(undefined);
    setLogChunks([]);
    setFollowLive(false);
    openLogMutation.reset();
    rollingLog.reset();
  };
  useEffect(() => {
    eventSourceRef.current?.close();
    eventSourceRef.current = undefined;
    if (!followLive || selectedLogId === undefined) {
      return;
    }
    const nextLine = (logChunks.at(-1)?.toLineNum ?? 0) + 1;
    const source = streamRollingLog(selectedLogId, nextLine);
    eventSourceRef.current = source;
    source.addEventListener('chunk', (event) => {
      const payload = JSON.parse((event as MessageEvent).data) as RollingLog;
      setLogChunks((current) => [...current, payload]);
    });
    source.addEventListener('end', () => {
      source.close();
      if (eventSourceRef.current === source) {
        eventSourceRef.current = undefined;
      }
      setFollowLive(false);
    });
    source.addEventListener('error', () => {
      source.close();
      if (eventSourceRef.current === source) {
        eventSourceRef.current = undefined;
      }
      setFollowLive(false);
      message.error('实时日志流已中断');
    });
    return () => {
      source.close();
      if (eventSourceRef.current === source) {
        eventSourceRef.current = undefined;
      }
    };
  }, [followLive, selectedLogId]);
  const submitClear = async () => {
    const values = await clearForm.validateFields();
    const selectedJobGroup = values.jobGroup && values.jobGroup > 0 ? values.jobGroup : (filters.jobGroup ?? 0);
    const selectedJobId = values.jobId && values.jobId > 0 ? values.jobId : (filters.jobId ?? 0);
    clearMutation.mutate({
      jobGroup: selectedJobGroup,
      jobId: selectedJobId,
      type: values.type
    });
  };
  return (
    <>
      <Typography.Title level={3}>调度日志</Typography.Title>
      <Card>
        <Form
          name="logSearch"
          form={searchForm}
          layout="inline"
          className="table-toolbar"
          onFinish={(values) => setFilters(toLogListFilters(values))}
        >
          <Form.Item label="筛选执行器" name="jobGroup">
            <InputNumber min={1} placeholder="执行器 ID" />
          </Form.Item>
          <Form.Item label="筛选任务" name="jobId">
            <InputNumber min={1} placeholder="任务 ID" />
          </Form.Item>
          <Form.Item label="日志状态" name="logStatus">
            <Select
              allowClear
              placeholder="全部"
              style={{ width: 140 }}
              options={[
                { value: 1, label: '成功' },
                { value: 2, label: '失败' },
                { value: 3, label: '运行中' }
              ]}
            />
          </Form.Item>
          <Form.Item label="触发码" name="triggerCode">
            <Select
              allowClear
              placeholder="全部"
              style={{ width: 140 }}
              options={[
                { value: 200, label: '200' },
                { value: 500, label: '500' }
              ]}
            />
          </Form.Item>
          <Form.Item label="执行码" name="handleCode">
            <Select
              allowClear
              placeholder="全部"
              style={{ width: 140 }}
              options={[
                { value: 0, label: '0' },
                { value: 200, label: '200' },
                { value: 500, label: '500' }
              ]}
            />
          </Form.Item>
          <Form.Item label="搜索 Handler" name="executorHandler">
            <Input allowClear placeholder="JobHandler" />
          </Form.Item>
          <Form.Item label="开始时间" name="triggerStart">
            <Input allowClear placeholder="YYYY-MM-DD HH:mm:ss" />
          </Form.Item>
          <Form.Item label="结束时间" name="triggerEnd">
            <Input allowClear placeholder="YYYY-MM-DD HH:mm:ss" />
          </Form.Item>
          <Form.Item>
            <Space>
              <Button type="primary" htmlType="submit">搜索</Button>
              <Button onClick={() => {
                searchForm.resetFields();
                setFilters({});
              }}>重置</Button>
            </Space>
          </Form.Item>
        </Form>
        <Form name="logClear" form={clearForm} layout="inline" initialValues={{ jobGroup: 0, jobId: 0, type: 9 }} onFinish={submitClear} className="table-toolbar">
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
          { title: '执行器 ID', dataIndex: 'jobGroup', width: 96 },
          { title: '任务 ID', dataIndex: 'jobId', width: 96 },
          {
            title: '执行器 / Handler',
            render: (_, record) => (
              <Space direction="vertical" size={4}>
                <Typography.Text>{record.executorHandler}</Typography.Text>
                <Typography.Text type="secondary">{record.executorAddress || '未返回执行器地址'}</Typography.Text>
              </Space>
            )
          },
          { title: '触发码', dataIndex: 'triggerCode', width: 96 },
          { title: '触发结果', render: (_, record) => renderLogStatus(record.triggerCode, record.triggerCode === 200 ? 200 : 0) },
          { title: '执行码', dataIndex: 'handleCode', width: 96 },
          { title: '执行结果', render: (_, record) => renderLogStatus(record.triggerCode, record.handleCode) },
          {
            title: '触发消息 / 执行消息',
            render: (_, record) => (
              <Space direction="vertical" size={4}>
                <Typography.Text ellipsis={{ tooltip: record.triggerMsg || '无触发消息' }}>
                  {record.triggerMsg || '无触发消息'}
                </Typography.Text>
                <Typography.Text type="secondary" ellipsis={{ tooltip: record.handleMsg || '无执行消息' }}>
                  {record.handleMsg || '无执行消息'}
                </Typography.Text>
              </Space>
            )
          },
          { title: '触发时间', dataIndex: 'triggerTime' },
          { title: '完成时间', dataIndex: 'handleTime' },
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
            <Space size={4}>
              <Typography.Text type="secondary">实时跟随</Typography.Text>
              <Switch checked={followLive} onChange={setFollowLive} disabled={selectedLogId === undefined || openLogMutation.isPending || isLogFinished(selectedLog)} />
            </Space>
            <Button onClick={loadNextChunk} loading={rollingLog.isPending} disabled={!latestChunk || latestChunk.end || openLogMutation.isPending}>
              加载更多
            </Button>
          </Space>
        }
      >
        {selectedLog ? (
          <Space direction="vertical" size={8} style={{ width: '100%', marginBottom: 16 }}>
            <Typography.Text>{`Handler: ${selectedLog.executorHandler}`}</Typography.Text>
            <Typography.Text>{`状态: ${selectedLog.triggerCode !== 200 ? '待触发' : selectedLog.handleCode === 200 ? '成功' : selectedLog.handleCode > 0 ? '失败' : '运行中'}`}</Typography.Text>
            <Typography.Text type="secondary">{`触发时间: ${selectedLog.triggerTime || '-'}`}</Typography.Text>
            <Typography.Text type="secondary">{`完成时间: ${selectedLog.handleTime || '-'}`}</Typography.Text>
            <Typography.Text type="secondary">{`地址: ${selectedLog.executorAddress || '未返回执行器地址'}`}</Typography.Text>
            <Typography.Text>{`触发消息: ${selectedLog.triggerMsg || '无触发消息'}`}</Typography.Text>
            <Typography.Text type="secondary">{`执行消息: ${selectedLog.handleMsg || '无执行消息'}`}</Typography.Text>
          </Space>
        ) : null}
        <pre className="log-viewer">
          {openLogMutation.isPending || (rollingLog.isPending && logChunks.length === 0) ? '加载中...' : logContent || '暂无日志内容'}
        </pre>
      </Drawer>
    </>
  );
}
