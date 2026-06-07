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
      <Card className="section-card" title="最近调度日志">
        <Table rowKey="id" dataSource={logs} columns={[
          { title: '日志 ID', dataIndex: 'id', width: 96 },
          { title: '执行器 ID', dataIndex: 'jobGroup', width: 96 },
          { title: '任务 ID', dataIndex: 'jobId' },
          {
            title: '执行器 / 地址',
            render: (_, record) => (
              <>
                <Typography.Text>{record.executorHandler}</Typography.Text>
                <br />
                <Typography.Text type="secondary">{record.executorAddress || '未分配地址'}</Typography.Text>
              </>
            )
          },
          { title: '触发码', dataIndex: 'triggerCode', width: 96 },
          { title: '执行码', dataIndex: 'handleCode', width: 96 },
          {
            title: '状态',
            render: (_, record) => renderRecentLogStatus(record.triggerCode, record.handleCode)
          },
          { title: '触发时间', dataIndex: 'triggerTime' },
          { title: '完成时间', dataIndex: 'handleTime' }
        ]} />
      </Card>
    </>
  );
}
