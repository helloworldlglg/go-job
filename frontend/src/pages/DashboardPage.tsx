import { Button, Card, Col, Drawer, Row, Space, Statistic, Switch, Table, Tag, Typography, message } from 'antd';
import { useMutation, useQuery } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { getLog, getRollingLog, listGroups, listJobs, listLogs, listReports, streamRollingLog, type JobLog, type RollingLog } from '../api/admin';
import { AsyncState } from '../components/AsyncState';
import { buildEmptyTableLocale } from '../components/EmptyTableLocale';
import { LogMessageBlock } from '../components/LogMessageBlock';
import { getErrorMessage } from '../lib/api-error';
import { useLocaleText } from '../locales';

function formatLocalDay(value: Date) {
  const year = value.getFullYear();
  const month = `${value.getMonth() + 1}`.padStart(2, '0');
  const day = `${value.getDate()}`.padStart(2, '0');
  return `${year}-${month}-${day}`;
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

function renderRecentLogStatus(t: ReturnType<typeof useLocaleText>, triggerCode: number, handleCode: number) {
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

function splitAddresses(value?: string) {
  return (value ?? '')
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean);
}

function collectOnlineAddresses(group: { registryList?: string; addressList?: string }) {
  const registryAddresses = splitAddresses(group.registryList);
  if (registryAddresses.length > 0) {
    return registryAddresses;
  }
  return splitAddresses(group.addressList);
}

function isLogFinished(log?: Pick<JobLog, 'triggerCode' | 'handleCode'>) {
  if (!log) {
    return false;
  }
  return log.triggerCode !== 200 || log.handleCode !== 0;
}

export function DashboardPage() {
  const t = useLocaleText();
  const [selectedLogId, setSelectedLogId] = useState<number>();
  const [selectedLog, setSelectedLog] = useState<JobLog>();
  const [logChunks, setLogChunks] = useState<RollingLog[]>([]);
  const [followLive, setFollowLive] = useState(false);
  const eventSourceRef = useRef<EventSource>();
  const { data: jobsData, isLoading: jobsLoading, error: jobsError } = useQuery({ queryKey: ['jobs'], queryFn: () => listJobs() });
  const { data: groupsData } = useQuery({ queryKey: ['groups'], queryFn: () => listGroups() });
  const { data: reportsData } = useQuery({ queryKey: ['reports'], queryFn: listReports });
  const { data: logsData } = useQuery({ queryKey: ['logs'], queryFn: () => listLogs() });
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
  const jobs = jobsData ?? [];
  const groups = groupsData ?? [];
  const reports = reportsData?.items ?? [];
  const logs = logsData ?? [];
  const today = formatLocalDay(new Date());
  const todayReport = reports.find((item) => String(item.triggerDay).slice(0, 10) === today) ?? reports[0];
  const recentLogDate = logs[0]?.triggerTime ? formatLocalDay(new Date(logs[0].triggerTime)) : '-';
  const latestReportDay = reportsData?.range?.latestTriggerDay ? String(reportsData.range.latestTriggerDay).slice(0, 10) : (reports[0]?.triggerDay ? String(reports[0].triggerDay).slice(0, 10) : '-');
  const earliestReportDay = reportsData?.range?.earliestTriggerDay ? String(reportsData.range.earliestTriggerDay).slice(0, 10) : (reports.length > 0 ? String(reports.at(-1)?.triggerDay ?? '').slice(0, 10) || '-' : '-');
  const runningJobs = jobs.filter((job) => job.triggerStatus === 1).length;
  const onlineExecutors = groups.filter((group) => collectOnlineAddresses(group).length > 0).length;
  const registryOnlineExecutors = groups.filter((group) => splitAddresses(group.registryList).length > 0).length;
  const manualFallbackExecutors = groups.filter((group) => splitAddresses(group.registryList).length === 0 && splitAddresses(group.addressList).length > 0).length;
  const todayDispatches = (todayReport?.runningCount ?? 0) + (todayReport?.sucCount ?? 0) + (todayReport?.failCount ?? 0);
  const resolveGroupTitle = (jobGroup?: number) => {
    const group = groups.find((item) => item.id === jobGroup);
    return group?.title || t.executorNumber(jobGroup);
  };
  const latestChunk = logChunks.at(-1);
  const logContent = logChunks
    .map((chunk) => chunk.content)
    .filter(Boolean)
    .join('\n');
  const recentLogSummary = logs.reduce((acc, item) => {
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
  const recentLogJobCount = new Set(logs.map((item) => item.jobId).filter((value): value is number => typeof value === 'number')).size;
  const recentLogGroupCount = new Set(logs.map((item) => item.jobGroup).filter((value): value is number => typeof value === 'number')).size;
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
      message.error(t.runtimeInterrupted);
    });
    return () => {
      source.close();
      if (eventSourceRef.current === source) {
        eventSourceRef.current = undefined;
      }
    };
  }, [followLive, selectedLogId, logChunks]);
  return (
    <>
      <Typography.Title level={3}>{t.dashboard}</Typography.Title>
      <Row gutter={16}>
        <Col span={4}>
          <Card>
            <Statistic title={t.runningJobs} value={runningJobs} />
            <Typography.Text type="secondary">{t.totalJobs(jobs.length)}</Typography.Text>
          </Card>
        </Col>
        <Col span={4}>
          <Card>
            <Statistic title={t.todayRunning} value={todayReport?.runningCount ?? 0} />
            <Typography.Text type="secondary">
              {todayDispatches > 0 ? t.dispatchSharePercent(Math.round(((todayReport?.runningCount ?? 0) / todayDispatches) * 100)) : t.noDispatchToday}
            </Typography.Text>
          </Card>
        </Col>
        <Col span={4}>
          <Card>
            <Statistic title={t.todaySuccess} value={todayReport?.sucCount ?? 0} />
            <Typography.Text type="secondary">
              {todayDispatches > 0 ? t.dispatchSharePercent(Math.round(((todayReport?.sucCount ?? 0) / todayDispatches) * 100)) : t.noDispatchToday}
            </Typography.Text>
          </Card>
        </Col>
        <Col span={4}>
          <Card>
            <Statistic title={t.todayFail} value={todayReport?.failCount ?? 0} />
            <Typography.Text type="secondary">
              {todayDispatches > 0 ? t.dispatchSharePercent(Math.round(((todayReport?.failCount ?? 0) / todayDispatches) * 100)) : t.noDispatchToday}
            </Typography.Text>
          </Card>
        </Col>
        <Col span={4}>
          <Card>
            <Statistic title={t.todayTotal} value={todayDispatches} />
            <Typography.Text type="secondary">{t.statsDate(String(todayReport?.triggerDay ?? '-').slice(0, 10))}</Typography.Text>
          </Card>
        </Col>
        <Col span={4}>
          <Card>
            <Statistic title={t.onlineExecutors} value={onlineExecutors} />
            <Typography.Text type="secondary">{t.autoManualSummary(registryOnlineExecutors, manualFallbackExecutors)}</Typography.Text>
          </Card>
        </Col>
      </Row>
      <Row gutter={16} style={{ marginTop: 16 }}>
        <Col span={12}>
          <Card title={t.reportRange}>
            <Row gutter={16}>
              <Col span={12}>
                <Statistic title={t.latestReportDate} value={latestReportDay} />
                <Typography.Text type="secondary">
                  {todayReport
                    ? t.runningSuccessFailSummary(todayReport.runningCount, todayReport.sucCount, todayReport.failCount)
                    : t.noLatestReportSummary}
                </Typography.Text>
              </Col>
              <Col span={12}>
                <Statistic title={t.earliestReportDate} value={earliestReportDay} />
                <Typography.Text type="secondary">{reports.length > 0 ? t.totalReportDaysSummary(reports.length) : t.noHistoryReport}</Typography.Text>
              </Col>
            </Row>
          </Card>
        </Col>
        <Col span={12}>
          <Card title={t.todayReportSummary}>
            <Space direction="vertical" size={4}>
              <Typography.Text>{t.runningSuccessFailSummary(todayReport?.runningCount ?? 0, todayReport?.sucCount ?? 0, todayReport?.failCount ?? 0)}</Typography.Text>
              <Typography.Text type="secondary">{t.onlineExecutorBreakdown(onlineExecutors, registryOnlineExecutors, manualFallbackExecutors)}</Typography.Text>
            </Space>
            <br />
            <Typography.Text type="secondary">{t.statsDate(String(todayReport?.triggerDay ?? '-').slice(0, 10))}</Typography.Text>
          </Card>
        </Col>
      </Row>
      <Card className="section-card" title={t.recentScheduleLogs}>
        <Space direction="vertical" size={4} style={{ marginBottom: 16 }}>
          <Typography.Text type="secondary">
            {logs.length > 0 ? t.matchedLogsCoverage(logs.length, recentLogJobCount, recentLogGroupCount) : t.noRecentLogs}
          </Typography.Text>
          {logs.length > 0 ? (
            <Typography.Text>
              {t.runningSuccessFailSummary(recentLogSummary.running, recentLogSummary.success, recentLogSummary.fail)}
            </Typography.Text>
          ) : null}
          <Typography.Text type="secondary">
            {t.recentLogsDateSummary(recentLogDate)}
          </Typography.Text>
          <Typography.Text type="secondary">
            {t.onlineExecutorBreakdown(onlineExecutors, registryOnlineExecutors, manualFallbackExecutors)}
          </Typography.Text>
        </Space>
        <AsyncState
          loading={jobsLoading}
          error={jobsError ? getErrorMessage(jobsError, t.loadDashboardFailed) : null}
          empty={logs.length === 0}
          emptyDescription={t.noLogsData}
        >
          <Table rowKey="id" dataSource={logs} locale={buildEmptyTableLocale(t.noLogsData)} columns={[
          { title: t.logId, dataIndex: 'id', width: 96 },
          {
            title: t.executor,
            render: (_, record) => (
              <Space direction="vertical" size={4}>
                <Typography.Text>{resolveGroupTitle(record.jobGroup)}</Typography.Text>
                <Typography.Text type="secondary">{`ID ${record.jobGroup}`}</Typography.Text>
              </Space>
            )
          },
          {
            title: t.taskExecutor,
            render: (_, record) => (
              <>
                <Typography.Text>{t.taskNumber(record.jobId)}</Typography.Text>
                <br />
                <Typography.Text type="secondary">{record.executorHandler}</Typography.Text>
              </>
            )
          },
          {
            title: t.scheduleRemarkExecuteRemark,
            render: (_, record) => <LogMessageBlock compact triggerMsg={record.triggerMsg} handleMsg={record.handleMsg} />
          },
          {
            title: t.address,
            render: (_, record) => (
              <>
                <Typography.Text>{record.executorAddress || t.unassignedAddress}</Typography.Text>
              </>
            )
          },
          {
            title: t.triggerHandleStatus,
            render: (_, record) => (
              <Space direction="vertical" size={4}>
                <Space wrap>
                  <Typography.Text>{t.triggerCodeText(record.triggerCode)}</Typography.Text>
                  {renderRecentLogStatus(t, record.triggerCode, record.triggerCode === 200 ? 200 : 0)}
                </Space>
                <Space wrap>
                  <Typography.Text type="secondary">{t.handleCodeText(record.handleCode)}</Typography.Text>
                  {renderRecentLogStatus(t, record.triggerCode, record.handleCode)}
                </Space>
              </Space>
            )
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
              <Button type="link" onClick={() => openLog(record.id)}>{t.viewLog}</Button>
            )
          }
          ]} />
        </AsyncState>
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
              <Switch checked={followLive} onChange={setFollowLive} disabled={selectedLogId === undefined || openLogMutation.isPending || isLogFinished(selectedLog)} />
            </Space>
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
