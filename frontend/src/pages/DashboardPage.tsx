import { Card, Col, Row, Statistic, Table, Tag, Typography } from 'antd';
import { useQuery } from '@tanstack/react-query';
import { listGroups, listJobs, listLogs, listReports } from '../api/admin';

function formatLocalDay(value: Date) {
  const year = value.getFullYear();
  const month = `${value.getMonth() + 1}`.padStart(2, '0');
  const day = `${value.getDate()}`.padStart(2, '0');
  return `${year}-${month}-${day}`;
}

function renderRecentLogStatus(triggerCode: number, handleCode: number) {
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

export function DashboardPage() {
  const { data: jobsData } = useQuery({ queryKey: ['jobs'], queryFn: () => listJobs() });
  const { data: groupsData } = useQuery({ queryKey: ['groups'], queryFn: () => listGroups() });
  const { data: reportsData } = useQuery({ queryKey: ['reports'], queryFn: listReports });
  const { data: logsData } = useQuery({ queryKey: ['logs'], queryFn: () => listLogs() });
  const jobs = jobsData ?? [];
  const groups = groupsData ?? [];
  const reports = reportsData ?? [];
  const logs = logsData ?? [];
  const today = formatLocalDay(new Date());
  const todayReport = reports.find((item) => String(item.triggerDay).slice(0, 10) === today) ?? reports[0];
  const latestReportDay = reports[0]?.triggerDay ? String(reports[0].triggerDay).slice(0, 10) : '-';
  const earliestReportDay = reports.length > 0 ? String(reports.at(-1)?.triggerDay ?? '').slice(0, 10) || '-' : '-';
  const runningJobs = jobs.filter((job) => job.triggerStatus === 1).length;
  const onlineExecutors = groups.filter((group) => {
    const registryList = group.registryList?.trim();
    const addressList = group.addressList?.trim();
    return Boolean(registryList || addressList);
  }).length;
  const todayDispatches = (todayReport?.runningCount ?? 0) + (todayReport?.sucCount ?? 0) + (todayReport?.failCount ?? 0);
  return (
    <>
      <Typography.Title level={3}>运行概览</Typography.Title>
      <Row gutter={16}>
        <Col span={4}><Card><Statistic title="运行中任务" value={runningJobs} /></Card></Col>
        <Col span={4}><Card><Statistic title="今日运行中" value={todayReport?.runningCount ?? 0} /></Card></Col>
        <Col span={4}><Card><Statistic title="今日成功" value={todayReport?.sucCount ?? 0} /></Card></Col>
        <Col span={4}><Card><Statistic title="今日失败" value={todayReport?.failCount ?? 0} /></Card></Col>
        <Col span={4}><Card><Statistic title="今日总量" value={todayDispatches} /></Card></Col>
        <Col span={4}><Card><Statistic title="在线执行器" value={onlineExecutors} /></Card></Col>
      </Row>
      <Row gutter={16} style={{ marginTop: 16 }}>
        <Col span={12}>
          <Card title="报表范围">
            <Row gutter={16}>
              <Col span={12}>
                <Statistic title="最新报表日期" value={latestReportDay} />
              </Col>
              <Col span={12}>
                <Statistic title="最早报表日期" value={earliestReportDay} />
              </Col>
            </Row>
          </Card>
        </Col>
        <Col span={12}>
          <Card title="今日报表摘要">
            <Typography.Text>{`运行中 ${todayReport?.runningCount ?? 0} / 成功 ${todayReport?.sucCount ?? 0} / 失败 ${todayReport?.failCount ?? 0}`}</Typography.Text>
            <br />
            <Typography.Text type="secondary">{`统计日期 ${String(todayReport?.triggerDay ?? '-').slice(0, 10)}`}</Typography.Text>
          </Card>
        </Col>
      </Row>
      <Card className="section-card" title="最近调度日志">
        <Table rowKey="id" dataSource={logs} columns={[
          { title: '日志 ID', dataIndex: 'id', width: 96 },
          { title: '执行器 ID', dataIndex: 'jobGroup', width: 96 },
          {
            title: '任务 / 执行器',
            render: (_, record) => (
              <>
                <Typography.Text>{`任务 #${record.jobId}`}</Typography.Text>
                <br />
                <Typography.Text type="secondary">{record.executorHandler}</Typography.Text>
              </>
            )
          },
          {
            title: '地址',
            render: (_, record) => (
              <>
                <Typography.Text>{record.executorAddress || '未分配地址'}</Typography.Text>
              </>
            )
          },
          { title: '触发码', dataIndex: 'triggerCode', width: 96 },
          { title: '执行码', dataIndex: 'handleCode', width: 96 },
          {
            title: '状态',
            render: (_, record) => renderRecentLogStatus(record.triggerCode, record.handleCode)
          },
          {
            title: '触发消息 / 执行消息',
            render: (_, record) => (
              <>
                <Typography.Text ellipsis={{ tooltip: record.triggerMsg || '无触发消息' }}>
                  {record.triggerMsg || '无触发消息'}
                </Typography.Text>
                <br />
                <Typography.Text type="secondary" ellipsis={{ tooltip: record.handleMsg || '无执行消息' }}>
                  {record.handleMsg || '无执行消息'}
                </Typography.Text>
              </>
            )
          },
          { title: '触发时间', dataIndex: 'triggerTime' },
          { title: '完成时间', dataIndex: 'handleTime' }
        ]} />
      </Card>
    </>
  );
}
