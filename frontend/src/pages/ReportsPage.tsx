import { Button, Card, Col, Drawer, Row, Space, Statistic, Switch, Table, Tag, Typography, message } from 'antd';
import { useMutation, useQuery } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { getLog, getRollingLog, listGroups, listLogs, listReports, streamRollingLog, type JobLog, type RollingLog } from '../api/admin';
import { LogMessageBlock } from '../components/LogMessageBlock';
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

export function ReportsPage() {
  const t = useLocaleText();
  const [selectedDay, setSelectedDay] = useState<string>();
  const [selectedLogId, setSelectedLogId] = useState<number>();
  const [selectedLog, setSelectedLog] = useState<JobLog>();
  const [logChunks, setLogChunks] = useState<RollingLog[]>([]);
  const [followLive, setFollowLive] = useState(false);
  const eventSourceRef = useRef<EventSource>();
  const { data: reportsData } = useQuery({ queryKey: ['reports'], queryFn: listReports });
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
      message.error(getErrorMessage(error, '加载日志详情失败'));
    }
  });
  const rollingLog = useMutation({
    mutationFn: ({ id, fromLineNum }: { id: number; fromLineNum: number }) => getRollingLog(id, fromLineNum),
    onSuccess: (chunk) => setLogChunks((current) => [...current, chunk]),
    onError: (error) => message.error(getErrorMessage(error, '加载日志失败'))
  });
  const data = reportsData ?? [];
  const groups = groupsData ?? [];
  const logs = logsData ?? [];
  const resolveGroupTitle = (jobGroup?: number) => {
    const group = groups.find((item) => item.id === jobGroup);
    return group?.title || `执行器 #${jobGroup ?? '-'}`;
  };
  const latestReport = data[0];
  const totals = data.reduce((acc, item) => ({
    running: acc.running + item.runningCount,
    success: acc.success + item.sucCount,
    fail: acc.fail + item.failCount
  }), { running: 0, success: 0, fail: 0 });
  const onlineExecutors = groups.filter((group) => splitAddresses(group.registryList).length > 0 || splitAddresses(group.addressList).length > 0).length;
  const registryOnlineExecutors = groups.filter((group) => splitAddresses(group.registryList).length > 0).length;
  const manualFallbackExecutors = groups.filter((group) => splitAddresses(group.registryList).length === 0 && splitAddresses(group.addressList).length > 0).length;
  const totalDispatches = totals.running + totals.success + totals.fail;
  const latestDay = data[0]?.triggerDay ? formatLocalDay(data[0].triggerDay) : '-';
  const earliestDay = data.length > 0 && data.at(-1)?.triggerDay ? formatLocalDay(data.at(-1)!.triggerDay) : '-';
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
      message.error('实时日志流已中断');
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
      <Typography.Title level={3}>{t.reportsPageTitle}</Typography.Title>
      <Row gutter={16}>
        <Col span={6}>
          <Card>
            <Statistic title={t.running} value={totals.running} />
            <Typography.Text type="secondary">
              {totalDispatches > 0 ? `占总量 ${Math.round((totals.running / totalDispatches) * 100)}%` : t.noDispatchTotal}
            </Typography.Text>
          </Card>
        </Col>
        <Col span={6}>
          <Card>
            <Statistic title={t.success} value={totals.success} />
            <Typography.Text type="secondary">
              {totalDispatches > 0 ? `占总量 ${Math.round((totals.success / totalDispatches) * 100)}%` : t.noDispatchTotal}
            </Typography.Text>
          </Card>
        </Col>
        <Col span={6}>
          <Card>
            <Statistic title={t.fail} value={totals.fail} />
            <Typography.Text type="secondary">
              {totalDispatches > 0 ? `占总量 ${Math.round((totals.fail / totalDispatches) * 100)}%` : t.noDispatchTotal}
            </Typography.Text>
          </Card>
        </Col>
        <Col span={6}>
          <Card>
            <Statistic title={t.totalDispatches} value={totalDispatches} />
            <Typography.Text type="secondary">{`在线执行器 ${onlineExecutors}，自动注册 ${registryOnlineExecutors} / 手动回退 ${manualFallbackExecutors}`}</Typography.Text>
          </Card>
        </Col>
      </Row>
      <Row gutter={16} style={{ marginTop: 16 }}>
        <Col span={12}>
          <Card>
            <Statistic title={t.latestReportDate} value={latestDay} />
            <Typography.Text type="secondary">
              {latestReport
                ? `运行中 ${latestReport.runningCount} / 成功 ${latestReport.sucCount} / 失败 ${latestReport.failCount}`
                : t.noLatestReport}
            </Typography.Text>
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
          </Card>
        </Col>
      </Row>
      <Row gutter={16} style={{ marginTop: 16 }}>
        <Col span={24}>
          <Card title={t.latestDailySummary}>
            <Space direction="vertical" size={4}>
              <Typography.Text>
                {latestReport
                  ? `日期 ${formatLocalDay(latestReport.triggerDay)}，运行中 ${latestReport.runningCount}，成功 ${latestReport.sucCount}，失败 ${latestReport.failCount}，总量 ${latestReport.runningCount + latestReport.sucCount + latestReport.failCount}`
                  : t.noReportData}
              </Typography.Text>
              <Typography.Text type="secondary">{`在线执行器 ${onlineExecutors}，其中自动注册 ${registryOnlineExecutors} / 手动回退 ${manualFallbackExecutors}`}</Typography.Text>
            </Space>
          </Card>
        </Col>
      </Row>
      <Card className="section-card" title={t.dispatchTrend}>
        <div className="report-chart" aria-label="调度趋势图">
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
        <Table rowKey="id" dataSource={data} columns={[
          { title: 'ID', dataIndex: 'id', width: 80 },
          { title: t.date, dataIndex: 'triggerDay', render: (value: string | Date) => formatLocalDay(value) },
          {
            title: t.dailyStats,
            render: (_, record) => (
              <>
                <Typography.Text>{`运行中 ${record.runningCount} / 成功 ${record.sucCount} / 失败 ${record.failCount}`}</Typography.Text>
              </>
            )
          },
          {
            title: t.executorSource,
            render: () => (
              <Space direction="vertical" size={4}>
                <Typography.Text>{`在线执行器 ${onlineExecutors}`}</Typography.Text>
                <Typography.Text type="secondary">{`自动注册 ${registryOnlineExecutors} / 手动回退 ${manualFallbackExecutors}`}</Typography.Text>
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
                  <Typography.Text type="secondary">{`运行中 ${record.runningCount} / 成功 ${record.sucCount} / 失败 ${record.failCount}`}</Typography.Text>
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
            {selectedDayLogs.length > 0 ? t.matchedLogs(selectedDayLogs.length) : t.noDailyLogs}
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
                    <Typography.Text type="secondary">{record.executorAddress || '未返回执行器地址'}</Typography.Text>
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
                      <Typography.Text>{`触发码 ${record.triggerCode}`}</Typography.Text>
                      {record.triggerCode !== 200 ? <Tag>待触发</Tag> : <Tag color="green">{t.triggered}</Tag>}
                    </Space>
                    <Space wrap>
                      <Typography.Text type="secondary">{`执行码 ${record.handleCode}`}</Typography.Text>
                      {record.triggerCode !== 200
                        ? <Tag>待触发</Tag>
                        : record.handleCode === 200
                          ? <Tag color="green">成功</Tag>
                          : record.handleCode > 0
                            ? <Tag color="red">失败</Tag>
                            : <Tag color="processing">运行中</Tag>}
                    </Space>
                  </Space>
                )
              },
              {
                title: t.triggerHandleTime,
                render: (_, record) => (
                  <Space direction="vertical" size={4}>
                    <Typography.Text type="secondary">{`触发：${record.triggerTime || '-'}`}</Typography.Text>
                    <Typography.Text type="secondary">{`完成：${record.handleTime || '-'}`}</Typography.Text>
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
                  <Typography.Text>{`执行器: ${resolveGroupTitle(selectedLog.jobGroup)}`}</Typography.Text>
                  <Typography.Text>{`Handler: ${selectedLog.executorHandler}`}</Typography.Text>
                  <Typography.Text>{`状态: ${selectedLog.triggerCode !== 200 ? '待触发' : selectedLog.handleCode === 200 ? '成功' : selectedLog.handleCode > 0 ? '失败' : '运行中'}`}</Typography.Text>
                  <Typography.Text type="secondary">{`执行器 ID: ${selectedLog.jobGroup}`}</Typography.Text>
                  <Typography.Text type="secondary">{`触发时间: ${selectedLog.triggerTime || '-'}`}</Typography.Text>
                  <Typography.Text type="secondary">{`完成时间: ${selectedLog.handleTime || '-'}`}</Typography.Text>
                  <Typography.Text type="secondary">{`地址: ${selectedLog.executorAddress || '未返回执行器地址'}`}</Typography.Text>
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
