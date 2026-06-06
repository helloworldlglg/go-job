import { Card, Col, Row, Statistic, Table, Typography } from 'antd';

export function DashboardPage() {
  return (
    <>
      <Typography.Title level={3}>运行概览</Typography.Title>
      <Row gutter={16}>
        <Col span={6}><Card><Statistic title="运行中任务" value={0} /></Card></Col>
        <Col span={6}><Card><Statistic title="今日成功" value={0} /></Card></Col>
        <Col span={6}><Card><Statistic title="今日失败" value={0} /></Card></Col>
        <Col span={6}><Card><Statistic title="在线执行器" value={0} /></Card></Col>
      </Row>
      <Card className="section-card" title="最近调度日志">
        <Table rowKey="id" dataSource={[]} columns={[
          { title: '任务', dataIndex: 'job' },
          { title: '执行器', dataIndex: 'executor' },
          { title: '状态', dataIndex: 'status' },
          { title: '触发时间', dataIndex: 'triggerTime' }
        ]} />
      </Card>
    </>
  );
}
