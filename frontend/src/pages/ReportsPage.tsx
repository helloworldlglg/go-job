import { Button, Card, Col, Drawer, Row, Space, Statistic, Switch, Table, Tag, Typography, message } from 'antd';
import { useMutation, useQuery } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { getLog, getRollingLog, listGroups, listLogs, listReports, streamRollingLog, type JobLog, type RollingLog } from '../api/admin';
import { AsyncState } from '../components/AsyncState';
import { buildEmptyTableLocale } from '../components/EmptyTableLocale';
import { LogMessageBlock } from '../components/LogMessageBlock';
import { PageHeader } from '../components/PageHeader';
import { getErrorMessage } from '../lib/api-error';
import { useLocaleText } from '../locales';

function formatLocalDay(value: string | Date) {
  const date = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(date.getTime())) {
    return String(value).slice(0, 10);
  }
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${year}-${month}-${day}`;
}

function splitAddresses(value?: string) {
  return (value ?? '')
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean);
}

function isLogFinished(log?: Pick<JobLog, 'triggerCode' | 'handleCode'>) {
  if (!log) {
    return false;
  }
  return log.triggerCode !== 200 || log.handleCode !== 0;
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

export function ReportsPage() {
  const t = useLocaleText();
  const [selectedDay, setSelectedDay] = useState<string>();
  const [selectedLogId, setSelectedLogId] = useState<number>();
  const [selectedLog, setSelectedLog] = useState<JobLog>();
  const [logChunks, setLogChunks] = useState<RollingLog[]>([]);
  const [followLive, setFollowLive] = useState(false);
  const eventSourceRef = useRef<EventSource>();
  const { data: reportsData, isLoading: reportsLoading, error: reportsError } = useQuery({ queryKey: ['reports'], queryFn: listReports });
  const { data: groupsData } = useQuery({ queryKey: ['groups'], queryFn: () => listGroups() });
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
  const data = reportsData?.items ?? [];
  const groups = groupsData ?? [];
  const logs = logsData ?? [];
  const resolveGroupTitle = (jobGroup?: number) => {
    const group = groups.find((item) => item.id === jobGroup);
    return group?.title || t.executorNumber(jobGroup);
  };
  const latestReport = reportsData?.latest ?? data[0];
  const totals = {
    running: reportsData?.summary?.runningCount ?? data.reduce((acc, item) => acc + item.runningCount, 0),
    success: reportsData?.summary?.sucCount ?? data.reduce((acc, item) => acc + item.sucCount, 0),
    fail: reportsData?.summary?.failCount ?? data.reduce((acc, item) => acc + item.failCount, 0)
  };
  const onlineExecutors = groups.filter((group) => splitAddresses(group.registryList).length > 0 || splitAddresses(group.addressList).length > 0).length;
  const registryOnlineExecutors = groups.filter((group) => splitAddresses(group.registryList).length > 0).length;
  const manualFallbackExecutors = groups.filter((group) => splitAddresses(group.registryList).length === 0 && splitAddresses(group.addressList).length > 0).length;
  const totalDispatches = totals.running + totals.success + totals.fail;
  const latestDay = reportsData?.range?.latestTriggerDay ? formatLocalDay(reportsData.range.latestTriggerDay) : (data[0]?.triggerDay ? formatLocalDay(data[0].triggerDay) : '-');
  const earliestDay = reportsData?.range?.earliestTriggerDay ? formatLocalDay(reportsData.range.earliestTriggerDay) : (data.length > 0 && data.at(-1)?.triggerDay ? formatLocalDay(data.at(-1)!.triggerDay) : '-');
  const latestDispatches = latestReport ? latestReport.runningCount + latestReport.sucCount + latestReport.failCount : 0;
  const earliestReport = data.length > 0 ? data.at(-1) : undefined;
  const earliestDispatches = earliestReport ? earliestReport.runningCount + earliestReport.sucCount + earliestReport.failCount : 0;
  const maxCount = Math.max(1, ...data.flatMap((item) => [item.runningCount, item.sucCount, item.failCount]));
  const latestChunk = logChunks.at(-1);
  const logContent = logChunks
    .map((chunk) => chunk.content)
    .filter(Boolean)
    .join('\n');
  const selectedDayLogs = selectedDay
    ? logs.filter((item) => {
      const triggerDay = item.triggerTime ? formatLocalDay(item.triggerTime) : '';
      const handleDay = item.handleTime ? formatLocalDay(item.handleTime) : '';
      return triggerDay === selectedDay || handleDay === selectedDay;
    })
    : [];
  const selectedDaySummary = selectedDayLogs.reduce((acc, item) => {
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
  const selectedDayJobCount = new Set(selectedDayLogs.map((item) => item.jobId).filter((value): value is number => typeof value === 'number')).size;
  const selectedDayGroupCount = new Set(selectedDayLogs.map((item) => item.jobGroup).filter((value): value is number => typeof value === 'number')).size;
  const openReportDay = (day: string) => {
    setSelectedDay(day);
    setSelectedLogId(undefined);
    setSelectedLog(undefined);
    setLogChunks([]);
    setFollowLive(false);
    openLogMutation.reset();
    rollingLog.reset();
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
      <PageHeader
        title={t.reportsPageTitle}
        breadcrumbs={[{ key: 'home', title: t.breadcrumbHome }, { key: 'reports', title: t.reportsPageTitle }]}
      />
      <Row gutter={16}>
        <Col span={6}>
          <Card>
            <Statistic title={t.running} value={totals.running} />
            <Typography.Text type="secondary">
              {totalDispatches > 0 ? t.totalSharePercent(Math.round((totals.running / totalDispatches) * 100)) : t.noDispatchTotal}
            </Typography.Text>
          </Card>
        </Col>
        <Col span={6}>
          <Card>
            <Statistic title={t.success} value={totals.success} />
            <Typography.Text type="secondary">
              {totalDispatches > 0 ? t.totalSharePercent(Math.round((totals.success / totalDispatches) * 100)) : t.noDispatchTotal}
            </Typography.Text>
          </Card>
        </Col>
        <Col span={6}>
          <Card>
            <Statistic title={t.fail} value={totals.fail} />
            <Typography.Text type="secondary">
              {totalDispatches > 0 ? t.totalSharePercent(Math.round((totals.fail / totalDispatches) * 100)) : t.noDispatchTotal}
            </Typography.Text>
          </Card>
        </Col>
        <Col span={6}>
          <Card>
            <Statistic title={t.totalDispatches} value={totalDispatches} />
            <Typography.Text type="secondary">{t.onlineExecutorBreakdown(onlineExecutors, registryOnlineExecutors, manualFallbackExecutors)}</Typography.Text>
          </Card>
        </Col>
      </Row>
      <Row gutter={16} style={{ marginTop: 16 }}>
        <Col span={12}>
          <Card>
            <Statistic title={t.latestReportDate} value={latestDay} />
            <Typography.Text type="secondary">
              {latestReport
                ? t.runningSuccessFailSummary(latestReport.runningCount, latestReport.sucCount, latestReport.failCount)
                : t.noLatestReport}
            </Typography.Text>
            {latestReport ? (
              <Typography.Text type="secondary">{t.dispatchTotalSummary(latestDispatches)}</Typography.Text>
            ) : null}
          </Card>
        </Col>
        <Col span={12}>
          <Card>
            <Statistic title={t.earliestReportDate} value={earliestDay} />
            <Typography.Text type="secondary">
              {data.length > 0 && data.at(-1)
                ? t.totalReportDays(data.length)
                : t.noEarliestReport}
            </Typography.Text>
            {earliestReport ? (
              <Typography.Text type="secondary">{t.dispatchTotalSummary(earliestDispatches)}</Typography.Text>
            ) : null}
          </Card>
        </Col>
      </Row>
      <Row gutter={16} style={{ marginTop: 16 }}>
        <Col span={24}>
          <Card title={t.latestDailySummary}>
            <Space direction="vertical" size={4}>
              <Typography.Text>
                {latestReport
                  ? t.latestDailyReportSummary(formatLocalDay(latestReport.triggerDay), latestReport.runningCount, latestReport.sucCount, latestReport.failCount, latestReport.runningCount + latestReport.sucCount + latestReport.failCount)
                  : t.noReportData}
              </Typography.Text>
              <Typography.Text type="secondary">{t.onlineExecutorBreakdown(onlineExecutors, registryOnlineExecutors, manualFallbackExecutors)}</Typography.Text>
            </Space>
          </Card>
        </Col>
      </Row>
      <Card className="section-card" title={t.dispatchTrend}>
        <div className="report-chart" aria-label={t.dispatchTrendChartAriaLabel}>
          {data.length === 0 ? (
            <div className="report-chart-empty">{t.noReportData}</div>
          ) : data.map((item) => (
            <div className="report-chart-row" key={item.id}>
              <span className="report-chart-date">{formatLocalDay(item.triggerDay)}</span>
              <span className="report-chart-track"><i className="report-chart-bar running" style={{ width: `${(item.runningCount / maxCount) * 100}%` }} /></span>
              <span className="report-chart-track"><i className="report-chart-bar success" style={{ width: `${(item.sucCount / maxCount) * 100}%` }} /></span>
              <span className="report-chart-track"><i className="report-chart-bar fail" style={{ width: `${(item.failCount / maxCount) * 100}%` }} /></span>
            </div>
          ))}
        </div>
      </Card>
      <Card className="section-card" title={t.reportDetails}>
        <AsyncState
          loading={reportsLoading}
          error={reportsError ? getErrorMessage(reportsError, t.loadReportsFailed) : null}
          empty={data.length === 0}
          emptyDescription={t.noReportsData}
        >
          <Table rowKey="id" dataSource={data} pagination={{ pageSize: 10, showSizeChanger: true }} locale={buildEmptyTableLocale(t.noReportsData)} columns={[
          { title: 'ID', dataIndex: 'id', width: 80 },
          { title: t.date, dataIndex: 'triggerDay', render: (value: string | Date) => formatLocalDay(value) },
          {
            title: t.dailyStats,
            render: (_, record) => (
              <>
                <Typography.Text>{t.runningSuccessFailSummary(record.runningCount, record.sucCount, record.failCount)}</Typography.Text>
              </>
            )
          },
          {
            title: t.executorSource,
            render: () => (
              <Space direction="vertical" size={4}>
                <Typography.Text>{`${t.onlineExecutors} ${onlineExecutors}`}</Typography.Text>
                <Typography.Text type="secondary">{t.autoManualSummary(registryOnlineExecutors, manualFallbackExecutors)}</Typography.Text>
              </Space>
            )
          },
          {
            title: t.total,
            render: (_, record) => {
              const total = record.runningCount + record.sucCount + record.failCount;
              return (
                <Space direction="vertical" size={4}>
                  <Typography.Text>{total}</Typography.Text>
                  <Typography.Text type="secondary">{t.reportRunningSuccessFailTotal(record.runningCount, record.sucCount, record.failCount, total)}</Typography.Text>
                </Space>
              );
            }
          },
          {
            title: t.actions,
            render: (_, record) => (
              <Button type="link" onClick={() => openReportDay(formatLocalDay(record.triggerDay))}>
                {t.viewDayLogs}
              </Button>
            )
          }
          ]} />
        </AsyncState>
      </Card>
      <Drawer
        title={t.dailyLogOverview(selectedDay)}
        open={Boolean(selectedDay)}
        onClose={() => {
          setSelectedDay(undefined);
          closeLog();
        }}
        width={860}
      >
        <Space direction="vertical" size={16} style={{ width: '100%' }}>
          <Typography.Text type="secondary">
            {selectedDayLogs.length > 0
              ? t.matchedLogsCoverage(selectedDayLogs.length, selectedDayJobCount, selectedDayGroupCount)
              : t.noDailyLogs}
          </Typography.Text>
          {selectedDayLogs.length > 0 ? (
            <Typography.Text>
              {t.runningSuccessFailSummary(selectedDaySummary.running, selectedDaySummary.success, selectedDaySummary.fail)}
            </Typography.Text>
          ) : null}
          <Typography.Text type="secondary">
            {t.onlineExecutorBreakdown(onlineExecutors, registryOnlineExecutors, manualFallbackExecutors)}
          </Typography.Text>
          <Table
            rowKey="id"
            size="small"
            pagination={{ pageSize: 5 }}
            dataSource={selectedDayLogs}
            columns={[
              { title: t.logId, dataIndex: 'id', width: 96 },
              { title: t.jobId, dataIndex: 'jobId', width: 96 },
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
                title: t.handlerAddress,
                render: (_, record) => (
                  <Space direction="vertical" size={4}>
                    <Typography.Text>{record.executorHandler}</Typography.Text>
                    <Typography.Text type="secondary">{record.executorAddress || t.unreturnedExecutorAddress}</Typography.Text>
                  </Space>
                )
              },
              {
                title: t.scheduleRemarkExecuteRemark,
                render: (_, record) => <LogMessageBlock compact triggerMsg={record.triggerMsg} handleMsg={record.handleMsg} />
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
            ]}
          />
          {selectedLogId !== undefined ? (
            <Card
              size="small"
              title={t.rollingLogCardTitle(selectedLogId)}
              extra={(
                <Space>
                  <Typography.Text type="secondary">
                    {latestChunk ? `${latestChunk.fromLineNum}-${latestChunk.toLineNum}` : '1-0'}
                  </Typography.Text>
                  <Space size={4}>
                    <Typography.Text type="secondary">{t.followLive}</Typography.Text>
                    <Switch checked={followLive} onChange={setFollowLive} disabled={openLogMutation.isPending || isLogFinished(selectedLog)} />
                  </Space>
                  <Button onClick={loadNextChunk} loading={rollingLog.isPending} disabled={!latestChunk || latestChunk.end || openLogMutation.isPending}>
                    {t.loadMore}
                  </Button>
                </Space>
              )}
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
            </Card>
          ) : null}
        </Space>
      </Drawer>
    </>
  );
}
