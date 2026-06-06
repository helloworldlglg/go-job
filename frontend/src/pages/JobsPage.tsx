import { PlusOutlined } from '@ant-design/icons';
import { Button, Card, Collapse, Form, Input, InputNumber, Modal, Select, Table, Typography } from 'antd';
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { JobInfo, listJobs, saveJob } from '../api/admin';

export function JobsPage() {
  const [open, setOpen] = useState(false);
  const [form] = Form.useForm<JobInfo>();
  const queryClient = useQueryClient();
  const { data = [] } = useQuery({ queryKey: ['jobs'], queryFn: listJobs });
  const mutation = useMutation({ mutationFn: saveJob, onSuccess: () => queryClient.invalidateQueries({ queryKey: ['jobs'] }) });
  return (
    <>
      <div className="page-title">
        <Typography.Title level={3}>任务管理</Typography.Title>
        <Button icon={<PlusOutlined />} type="primary" onClick={() => setOpen(true)}>新增任务</Button>
      </div>
      <Card>
        <Table rowKey="id" dataSource={data} columns={[
          { title: '任务描述', dataIndex: 'jobDesc' },
          { title: '负责人', dataIndex: 'author' },
          { title: '调度类型', dataIndex: 'scheduleType' },
          { title: '调度配置', dataIndex: 'scheduleConf' },
          { title: 'Handler', dataIndex: 'executorHandler' }
        ]} />
      </Card>
      <Modal title="新增 / 编辑任务" open={open} width={760} onCancel={() => setOpen(false)} onOk={() => form.submit()}>
        <Form form={form} layout="vertical" onFinish={(values) => mutation.mutate(values, { onSuccess: () => setOpen(false) })} initialValues={{ jobGroup: 1, scheduleType: 'CRON', executorRouteStrategy: 'FIRST' }}>
          <Form.Item name="jobDesc" label="任务描述" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="jobGroup" label="执行器 ID" rules={[{ required: true }]}><InputNumber min={1} /></Form.Item>
          <Form.Item name="author" label="负责人" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="scheduleType" label="调度类型"><Select options={[{ value: 'CRON' }, { value: 'FIX_RATE' }, { value: 'FIX_DELAY' }]} /></Form.Item>
          <Form.Item name="scheduleConf" label="Cron / 间隔配置" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="executorHandler" label="JobHandler" rules={[{ required: true }]}><Input /></Form.Item>
          <Collapse items={[{ key: 'advanced', label: '高级配置', children: (
            <>
              <Form.Item name="executorRouteStrategy" label="路由策略"><Select options={[{ value: 'FIRST' }, { value: 'ROUND' }, { value: 'FAILOVER' }, { value: 'SHARDING_BROADCAST' }]} /></Form.Item>
              <Form.Item name="executorParam" label="任务参数"><Input.TextArea /></Form.Item>
              <Form.Item name="alarmEmail" label="告警邮箱"><Input /></Form.Item>
            </>
          ) }]} />
        </Form>
      </Modal>
    </>
  );
}
