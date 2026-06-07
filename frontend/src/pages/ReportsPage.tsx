import { Card, Col, Row, Statistic, Table, Typography } from 'antd';
import { useQuery } from '@tanstack/react-query';
import { listReports } from '../api/admin';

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

export function ReportsPage() {
  const { data: reportsData } = useQuery({ queryKey: ['reports'], queryFn: listReports });
  const data = reportsData ?? [];
  const latestReport = data[0];
  const totals = data.reduce((acc, item) => ({
    running: acc.running + item.runningCount,
    success: acc.success + item.sucCount,
    fail: acc.fail + item.failCount
  }), { running: 0, success: 0, fail: 0 });
  const totalDispatches = totals.running + totals.success + totals.fail;
  const latestDay = data[0]?.triggerDay ? formatLocalDay(data[0].triggerDay) : '-';
  const earliestDay = data.length > 0 && data.at(-1)?.triggerDay ? formatLocalDay(data.at(-1)!.triggerDay) : '-';
  const maxCount = Math.max(1, ...data.flatMap((item) => [item.runningCount, item.sucCount, item.failCount]));
  return (
    <>
      <Typography.Title level={3}>运行报表</Typography.Title>
      <Row gutter={16}>
        <Col span={6}><Card><Statistic title="运行中" value={totals.running} /></Card></Col>
        <Col span={6}><Card><Statistic title="成功" value={totals.success} /></Card></Col>
        <Col span={6}><Card><Statistic title="失败" value={totals.fail} /></Card></Col>
        <Col span={6}><Card><Statistic title="累计调度总量" value={totalDispatches} /></Card></Col>
      </Row>
      <Row gutter={16} style={{ marginTop: 16 }}>
        <Col span={12}><Card><Statistic title="最新报表日期" value={latestDay} /></Card></Col>
        <Col span={12}><Card><Statistic title="最早报表日期" value={earliestDay} /></Card></Col>
      </Row>
      <Row gutter={16} style={{ marginTop: 16 }}>
        <Col span={24}>
          <Card title="最新日报摘要">
            <Typography.Text>
              {latestReport
                ? `日期 ${formatLocalDay(latestReport.triggerDay)}，运行中 ${latestReport.runningCount}，成功 ${latestReport.sucCount}，失败 ${latestReport.failCount}，总量 ${latestReport.runningCount + latestReport.sucCount + latestReport.failCount}`
                : '暂无报表数据'}
            </Typography.Text>
          </Card>
        </Col>
      </Row>
      <Card className="section-card" title="调度趋势">
        <div className="report-chart" aria-label="调度趋势图">
          {data.length === 0 ? (
            <div className="report-chart-empty">暂无报表数据</div>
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
      <Card className="section-card" title="报表明细">
        <Table rowKey="id" dataSource={data} columns={[
          { title: 'ID', dataIndex: 'id', width: 80 },
          { title: '日期', dataIndex: 'triggerDay', render: (value: string | Date) => formatLocalDay(value) },
          {
            title: '日统计',
            render: (_, record) => (
              <>
                <Typography.Text>{`运行中 ${record.runningCount} / 成功 ${record.sucCount} / 失败 ${record.failCount}`}</Typography.Text>
              </>
            )
          },
          {
            title: '总量',
            render: (_, record) => record.runningCount + record.sucCount + record.failCount
          }
        ]} />
      </Card>
    </>
  );
}
