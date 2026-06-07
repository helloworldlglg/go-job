import { CopyOutlined, DeleteOutlined, DownloadOutlined, PauseCircleOutlined, PlayCircleOutlined, StopOutlined } from '@ant-design/icons';
import { Button, Card, DatePicker, Drawer, Form, Input, InputNumber, Popconfirm, Select, Space, Switch, Table, Tag, Typography, message } from 'antd';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { clearLogs, getLog, getRollingLog, killLog, listGroups, listLogs, streamRollingLog, type JobLog, type LogListFilters, type RollingLog } from '../api/admin';
import { LogMessageBlock } from '../components/LogMessageBlock';
import { PageHeader } from '../components/PageHeader';
import { buildEmptyTableLocale } from '../components/EmptyTableLocale';
import { getErrorMessage } from '../lib/api-error';
import { useLocaleText } from '../locales';
import { useAuthStore } from '../stores/auth';
import { type Dayjs } from 'dayjs';

type LogSearchForm = Omit<LogListFilters, 'filterTime'> & {
  triggerRange?: [Dayjs, Dayjs];
};

export function toLogListFilters(values: LogSearchForm): LogListFilters {
  const { triggerRange, ...filters } = values;
  if (triggerRange?.[0] && triggerRange?.[1]) {
    return {
      ...filters,
      filterTime: `${triggerRange[0].format('YYYY-MM-DD HH:mm:ss')} - ${triggerRange[1].format('YYYY-MM-DD HH:mm:ss')}`
    };
  }
  return filters;
}

function resolveLogStatusText(t: ReturnType<typeof useLocaleText>, triggerCode: number, handleCode: number) {
  if (triggerCode !== 200) {
    return t.pending;
  }
  if (handleCode === 200) {
    return t.success;
  }
  if (handleCode > 0) {
    return t.fail;
  }
  return t.running;
}

function renderLogStatus(t: ReturnType<typeof useLocaleText>, triggerCode: number, handleCode: number) {
  const status = resolveLogStatusText(t, triggerCode, handleCode);
  if (status === t.success) {
    return <Tag color="green">{status}</Tag>;
  }
  if (status === t.fail) {
    return <Tag color="red">{status}</Tag>;
  }
  if (status === t.running) {
    return <Tag color="processing">{status}</Tag>;
  }
  return <Tag>{status}</Tag>;
}

function isLogFinished(log?: Pick<JobLog, 'triggerCode' | 'handleCode'>) {
  if (!log) {
    return false;
  }
  return log.triggerCode !== 200 || log.handleCode !== 0;
}

export function LogsPage() {
  const t = useLocaleText();
  const role = useAuthStore((state) => state.user?.role);
  const isAdmin = role === 1;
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
  const { data: groups = [] } = useQuery({ queryKey: ['job-groups', 'log-options'], queryFn: () => listGroups() });
  const logSummary = data.reduce((acc, item) => {
    const status = resolveLogStatusText(t, item.triggerCode, item.handleCode);
    if (status === t.success) {
      acc.success += 1;
    } else if (status === t.fail) {
      acc.fail += 1;
    } else if (status === t.running) {
      acc.running += 1;
    }
    return acc;
  }, { running: 0, success: 0, fail: 0 });
  const matchedJobCount = new Set(data.map((item) => item.jobId).filter((value): value is number => typeof value === 'number')).size;
  const matchedGroupCount = new Set(data.map((item) => item.jobGroup).filter((value): value is number => typeof value === 'number')).size;
  const onlineExecutors = groups.filter((group) => {
    const registryAddresses = (group.registryList ?? '')
      .split(',')
      .map((item) => item.trim())
      .filter(Boolean);
    const manualAddresses = (group.addressList ?? '')
      .split(',')
      .map((item) => item.trim())
      .filter(Boolean);
    return registryAddresses.length > 0 || manualAddresses.length > 0;
  }).length;
  const registryOnlineExecutors = groups.filter((group) => (group.registryList ?? '')
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean).length > 0).length;
  const manualFallbackExecutors = groups.filter((group) => {
    const registryAddresses = (group.registryList ?? '')
      .split(',')
      .map((item) => item.trim())
      .filter(Boolean);
    const manualAddresses = (group.addressList ?? '')
      .split(',')
      .map((item) => item.trim())
      .filter(Boolean);
    return registryAddresses.length === 0 && manualAddresses.length > 0;
  }).length;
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
      message.error(getErrorMessage(error, t.loadLogDetailFailed));
    }
  });
  const rollingLog = useMutation({
    mutationFn: ({ id, fromLineNum }: { id: number; fromLineNum: number }) => getRollingLog(id, fromLineNum),
    onSuccess: (chunk) => setLogChunks((current) => [...current, chunk]),
    onError: (error) => message.error(getErrorMessage(error, t.loadLogFailed))
  });
  const killMutation = useMutation({
    mutationFn: killLog,
    onSuccess: (result) => {
      const summary = result.summary?.trim();
      message.success(summary ? `${t.terminated}，${summary}` : t.terminated);
      queryClient.invalidateQueries({ queryKey: ['logs'] });
      queryClient.invalidateQueries({ queryKey: ['reports'] });
    },
    onError: (error) => message.error(getErrorMessage(error, t.terminateLogFailed))
  });
  const clearMutation = useMutation({
    mutationFn: clearLogs,
    onSuccess: (result) => {
      const summary = result.summary?.trim();
      message.success(summary ? summary : (result.affected !== undefined ? `${t.cleared}，${result.affected}` : t.cleared));
      queryClient.invalidateQueries({ queryKey: ['logs'] });
      queryClient.invalidateQueries({ queryKey: ['reports'] });
    },
    onError: (error) => message.error(getErrorMessage(error, t.clearLogsFailed))
  });
  const latestChunk = logChunks.at(-1);
  const logContent = logChunks
    .map((chunk) => chunk.content)
    .filter(Boolean)
    .join('\n');
  const resolveGroupTitle = (jobGroup?: number) => {
    const group = groups.find((item) => item.id === jobGroup);
    return group?.title || t.executorNumber(jobGroup);
  };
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
  const toggleFollowLive = (checked: boolean) => {
    setFollowLive(checked);
    if (checked) {
      return;
    }
    eventSourceRef.current?.close();
    eventSourceRef.current = undefined;
  };
  const copyLogContent = async () => {
    if (!logContent.trim()) {
      message.warning(t.noLogContent);
      return;
    }
    try {
      await navigator.clipboard.writeText(logContent);
      message.success(t.logCopied);
    } catch {
      message.error(t.copyLogFailed);
    }
  };
  const downloadLogContent = () => {
    if (!logContent.trim()) {
      message.warning(t.noLogContent);
      return;
    }
    const blob = new Blob([logContent], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `rolling-log-${selectedLogId ?? 'unknown'}.log`;
    document.body.appendChild(link);
    link.click();
    link.remove();
    URL.revokeObjectURL(url);
    message.success(t.logDownloaded);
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
      message.error(t.runtimeInterrupted);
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
      <PageHeader
        title={t.logsPageTitle}
        breadcrumbs={[{ key: 'home', title: t.breadcrumbHome }, { key: 'logs', title: t.logsPageTitle }]}
      />
      <Card>
        <Form
          name="logSearch"
          form={searchForm}
          layout="inline"
          className="table-toolbar"
          onFinish={(values) => setFilters(toLogListFilters(values))}
        >
          <Form.Item label={t.filterExecutor} name="jobGroup">
            <Select
              allowClear
              showSearch
              placeholder={t.allExecutors}
              style={{ width: 220 }}
              optionFilterProp="label"
              options={groups.map((group) => ({
                value: group.id,
                label: group.id ? `${group.title} (ID ${group.id})` : group.title
              }))}
            />
          </Form.Item>
          <Form.Item label={t.filterJob} name="jobId">
            <InputNumber min={1} placeholder={t.jobId} />
          </Form.Item>
          <Form.Item label={t.logStatus} name="logStatus">
            <Select
              allowClear
              placeholder={t.allOption}
              style={{ width: 140 }}
              options={[
                { value: 1, label: t.logStatusSuccess },
                { value: 2, label: t.logStatusFail },
                { value: 3, label: t.logStatusRunning }
              ]}
            />
          </Form.Item>
          <Form.Item label={t.triggerCode} name="triggerCode">
            <Select
              allowClear
              placeholder={t.allOption}
              style={{ width: 140 }}
              options={[
                { value: 200, label: '200' },
                { value: 500, label: '500' }
              ]}
            />
          </Form.Item>
          <Form.Item label={t.handleCode} name="handleCode">
            <Select
              allowClear
              placeholder={t.allOption}
              style={{ width: 140 }}
              options={[
                { value: 0, label: '0' },
                { value: 200, label: '200' },
                { value: 500, label: '500' }
              ]}
            />
          </Form.Item>
          <Form.Item label={t.searchHandler} name="executorHandler">
            <Input allowClear placeholder="JobHandler" />
          </Form.Item>
          <Form.Item label={t.scheduleTime} name="triggerRange">
            <DatePicker.RangePicker
              allowClear
              showTime
              format="YYYY-MM-DD HH:mm:ss"
              placeholder={[t.startTime, t.endTime]}
            />
          </Form.Item>
          <Form.Item>
            <Space>
              <Button type="primary" htmlType="submit">{t.search}</Button>
              <Button onClick={() => {
                searchForm.resetFields();
                setFilters({});
              }}>{t.reset}</Button>
            </Space>
          </Form.Item>
        </Form>
        {isAdmin ? (
          <Form name="logClear" form={clearForm} layout="inline" initialValues={{ jobGroup: 0, jobId: 0, type: 9 }} onFinish={submitClear} className="table-toolbar">
            <Form.Item label={t.executorId} name="jobGroup">
              <Select
                allowClear
                showSearch
                placeholder={t.inheritCurrentFilter}
                style={{ width: 220 }}
                optionFilterProp="label"
                options={[
                  { value: 0, label: t.inheritCurrentFilterAllExecutors },
                  ...groups.map((group) => ({
                    value: group.id,
                    label: group.id ? `${group.title} (ID ${group.id})` : group.title
                  }))
                ]}
              />
            </Form.Item>
            <Form.Item label={t.jobId} name="jobId">
              <InputNumber min={0} />
            </Form.Item>
            <Form.Item label={t.clearType} name="type" rules={[{ required: true }]}>
              <Select
                style={{ width: 180 }}
                options={[
                  { value: 1, label: t.oneMonthAgo },
                  { value: 2, label: t.threeMonthsAgo },
                  { value: 3, label: t.sixMonthsAgo },
                  { value: 4, label: t.oneYearAgo },
                  { value: 5, label: t.keepRecentLogs(1000) },
                  { value: 6, label: t.keepRecentLogs(10000) },
                  { value: 7, label: t.keepRecentLogs(30000) },
                  { value: 8, label: t.keepRecentLogs(100000) },
                  { value: 9, label: t.allLogs }
                ]}
              />
            </Form.Item>
            <Form.Item>
              <Button icon={<DeleteOutlined />} danger htmlType="submit" loading={clearMutation.isPending}>
                {t.clearLogs}
              </Button>
            </Form.Item>
          </Form>
        ) : null}
        <Space direction="vertical" size={4} style={{ marginBottom: 16 }}>
          <Typography.Text type="secondary">
            {t.currentFilterSummary(filters.jobGroup ? `${resolveGroupTitle(filters.jobGroup)} (ID ${filters.jobGroup})` : t.allOption, filters.jobId ? String(filters.jobId) : t.allOption, filters.executorHandler || t.allOption)}
          </Typography.Text>
          <Typography.Text type="secondary">
            {t.currentTimeRangeSummary(filters.filterTime || t.allOption)}
          </Typography.Text>
          <Typography.Text>
            {data.length > 0 ? t.matchedLogsCoverage(data.length, matchedJobCount, matchedGroupCount) : t.noLogData}
          </Typography.Text>
          {data.length > 0 ? (
            <Typography.Text type="secondary">
              {t.runningSuccessFailSummary(logSummary.running, logSummary.success, logSummary.fail)}
            </Typography.Text>
          ) : null}
          <Typography.Text type="secondary">
            {t.onlineExecutorBreakdown(onlineExecutors, registryOnlineExecutors, manualFallbackExecutors)}
          </Typography.Text>
          {isAdmin ? (
            <Typography.Text type="secondary">
              {t.clearFormHint(clearForm.getFieldValue('type') ?? 9)}
            </Typography.Text>
          ) : null}
        </Space>
        <Table rowKey="id" dataSource={data} pagination={{ pageSize: 10, showSizeChanger: true }} locale={buildEmptyTableLocale(t.noLogsData)} columns={[
          { title: t.logId, dataIndex: 'id', width: 96 },
          {
            title: t.executor,
            dataIndex: 'jobGroup',
            width: 180,
            render: (value: number) => (
              <Space direction="vertical" size={0}>
                <Typography.Text>{resolveGroupTitle(value)}</Typography.Text>
                <Typography.Text type="secondary">{`ID ${value}`}</Typography.Text>
              </Space>
            )
          },
          { title: t.jobId, dataIndex: 'jobId', width: 96 },
          {
            title: t.executorHandlerLabel,
            render: (_, record) => (
              <Space direction="vertical" size={4}>
                <Typography.Text>{record.executorHandler}</Typography.Text>
                <Typography.Text type="secondary">{record.executorAddress || t.unreturnedExecutorAddress}</Typography.Text>
              </Space>
            )
          },
          {
            title: t.triggerHandleStatus,
            render: (_, record) => (
              <Space direction="vertical" size={4}>
                <Space wrap>
                  <Typography.Text>{t.triggerCodeText(record.triggerCode)}</Typography.Text>
                  {renderLogStatus(t, record.triggerCode, record.triggerCode === 200 ? 200 : 0)}
                </Space>
                <Space wrap>
                  <Typography.Text type="secondary">{t.handleCodeText(record.handleCode)}</Typography.Text>
                  {renderLogStatus(t, record.triggerCode, record.handleCode)}
                </Space>
              </Space>
            )
          },
          {
            title: t.triggerHandleMessage,
            render: (_, record) => <LogMessageBlock compact triggerMsg={record.triggerMsg} handleMsg={record.handleMsg} />
          },
          {
            title: t.triggerHandleTime,
            render: (_, record) => (
              <Space direction="vertical" size={4}>
                <Typography.Text type="secondary">{t.triggerAtText(record.triggerTime)}</Typography.Text>
                <Typography.Text type="secondary">{t.finishAtText(record.handleTime)}</Typography.Text>
              </Space>
            )
          },
          {
            title: t.actions,
            render: (_, record) => (
              <Space>
                <Button type="link" onClick={() => openLog(record.id)}>{t.viewLog}</Button>
                {isAdmin ? (
                  <Popconfirm
                    title={t.terminateLog}
                    okText={t.terminate}
                    cancelText={t.cancel}
                    okButtonProps={{ 'aria-label': t.confirmTerminateLogAriaLabel(record.id) }}
                    onConfirm={() => killMutation.mutate(record.id)}
                  >
                    <Button
                      type="link"
                      danger
                      icon={<StopOutlined />}
                      disabled={record.triggerCode !== 200 || record.handleCode !== 0}
                      loading={killMutation.isPending}
                    >
                      {t.terminate}
                    </Button>
                  </Popconfirm>
                ) : null}
              </Space>
            )
          }
        ]} />
      </Card>
      <Drawer
        title={t.rollingLogTitle(selectedLogId)}
        open={selectedLogId !== undefined}
        onClose={closeLog}
        width={720}
        extra={
          <Space>
            <Typography.Text type="secondary">
              {latestChunk ? `${latestChunk.fromLineNum}-${latestChunk.toLineNum}` : '1-0'}
            </Typography.Text>
            <Space size={4}>
              <Typography.Text type="secondary">{t.followLive}</Typography.Text>
              <Switch checked={followLive} onChange={toggleFollowLive} disabled={selectedLogId === undefined || openLogMutation.isPending || isLogFinished(selectedLog)} />
            </Space>
            <Button icon={followLive ? <PauseCircleOutlined /> : <PlayCircleOutlined />} onClick={() => toggleFollowLive(!followLive)} disabled={selectedLogId === undefined || openLogMutation.isPending || isLogFinished(selectedLog)}>
              {followLive ? t.pauseLive : t.resumeLive}
            </Button>
            <Button icon={<CopyOutlined />} onClick={copyLogContent} disabled={!logContent.trim()}>
              {t.copyLog}
            </Button>
            <Button icon={<DownloadOutlined />} onClick={downloadLogContent} disabled={!logContent.trim()}>
              {t.downloadLog}
            </Button>
            <Button onClick={loadNextChunk} loading={rollingLog.isPending} disabled={!latestChunk || latestChunk.end || openLogMutation.isPending}>
              {t.loadMore}
            </Button>
          </Space>
        }
      >
        {selectedLog ? (
          <Space direction="vertical" size={8} style={{ width: '100%', marginBottom: 16 }}>
            <Typography.Text>{t.executorNameText(resolveGroupTitle(selectedLog.jobGroup))}</Typography.Text>
            <Typography.Text>{t.handlerText(selectedLog.executorHandler)}</Typography.Text>
            <Typography.Text>{t.statusText(resolveLogStatusText(t, selectedLog.triggerCode, selectedLog.handleCode))}</Typography.Text>
            <Typography.Text type="secondary">{t.executorIdText(selectedLog.jobGroup)}</Typography.Text>
            <Typography.Text type="secondary">{t.triggerTimeText(selectedLog.triggerTime)}</Typography.Text>
            <Typography.Text type="secondary">{t.finishTimeText(selectedLog.handleTime)}</Typography.Text>
            <Typography.Text type="secondary">{`${t.address}: ${selectedLog.executorAddress || t.unreturnedExecutorAddress}`}</Typography.Text>
            <LogMessageBlock triggerMsg={selectedLog.triggerMsg} handleMsg={selectedLog.handleMsg} />
          </Space>
        ) : null}
        <pre className="log-viewer">
          {openLogMutation.isPending || (rollingLog.isPending && logChunks.length === 0) ? t.loading : logContent || t.noLogContent}
        </pre>
      </Drawer>
    </>
  );
}
