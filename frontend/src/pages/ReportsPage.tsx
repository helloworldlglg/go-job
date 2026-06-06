import { Card, Col, Row, Statistic, Table, Typography } from 'antd';
import { useQuery } from '@tanstack/react-query';
import { listReports } from '../api/admin';

export function ReportsPage() {
  const { data = [] } = useQuery({ queryKey: ['reports'], queryFn: listReports });
  const totals = data.reduce((acc, item) => ({
    running: acc.running + item.runningCount,
    success: acc.success + item.sucCount,
    fail: acc.fail + item.failCount
  }), { running: 0, success: 0, fail: 0 });
  return (
    <>
      <Typography.Title level={3}>运行报表</Typography.Title>
      <Row gutter={16}>
        <Col span={8}><Card><Statistic title="运行中" value={totals.running} /></Card></Col>
        <Col span={8}><Card><Statistic title="成功" value={totals.success} /></Card></Col>
        <Col span={8}><Card><Statistic title="失败" value={totals.fail} /></Card></Col>
      </Row>
      <Card className="section-card">
        <Table rowKey="id" dataSource={data} columns={[
          { title: '日期', dataIndex: 'triggerDay' },
          { title: '运行中', dataIndex: 'runningCount' },
          { title: '成功', dataIndex: 'sucCount' },
          { title: '失败', dataIndex: 'failCount' }
        ]} />
      </Card>
    </>
  );
}
