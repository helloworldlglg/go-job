import { PlusOutlined } from '@ant-design/icons';
import { Button, Card, Collapse, Form, Input, InputNumber, Modal, Popconfirm, Select, Space, Table, Tag, Typography, message } from 'antd';
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { JobInfo, deleteJob, listJobs, saveJob, startJob, stopJob, triggerJob } from '../api/admin';

export function JobsPage() {
  const [open, setOpen] = useState(false);
  const [form] = Form.useForm<JobInfo>();
  const queryClient = useQueryClient();
  const { data = [] } = useQuery({ queryKey: ['jobs'], queryFn: listJobs });
  const mutation = useMutation({ mutationFn: saveJob, onSuccess: () => queryClient.invalidateQueries({ queryKey: ['jobs'] }) });
  const deleteMutation = useMutation({ mutationFn: deleteJob, onSuccess: () => queryClient.invalidateQueries({ queryKey: ['jobs'] }) });
  const startMutation = useMutation({ mutationFn: startJob, onSuccess: () => queryClient.invalidateQueries({ queryKey: ['jobs'] }) });
  const stopMutation = useMutation({ mutationFn: stopJob, onSuccess: () => queryClient.invalidateQueries({ queryKey: ['jobs'] }) });
  const triggerMutation = useMutation({ mutationFn: triggerJob, onSuccess: () => queryClient.invalidateQueries({ queryKey: ['logs'] }) });
  const openEditor = (job?: JobInfo) => {
    form.setFieldsValue(job ?? { jobGroup: 1, scheduleType: 'CRON', executorRouteStrategy: 'FIRST', jobDesc: '', author: '', scheduleConf: '', executorHandler: '' });
    setOpen(true);
  };
  return (
    <>
      <div className="page-title">
        <Typography.Title level={3}>任务管理</Typography.Title>
        <Button icon={<PlusOutlined />} type="primary" onClick={() => openEditor()}>新增任务</Button>
      </div>
      <Card>
        <Table rowKey="id" dataSource={data} columns={[
          { title: '任务描述', dataIndex: 'jobDesc' },
          { title: '负责人', dataIndex: 'author' },
          { title: '调度类型', dataIndex: 'scheduleType' },
          { title: '调度配置', dataIndex: 'scheduleConf' },
          { title: 'Handler', dataIndex: 'executorHandler' },
          { title: '状态', dataIndex: 'triggerStatus', render: (value: number) => value === 1 ? <Tag color="green">运行中</Tag> : <Tag>已停止</Tag> },
          { title: '操作', render: (_, record) => (
            <Space wrap>
              <Button type="link" onClick={() => openEditor(record)}>编辑</Button>
              {record.triggerStatus === 1 ? (
                <Popconfirm title="停止任务" onConfirm={() => record.id && stopMutation.mutate(record.id, { onSuccess: () => message.success('已停止') })}>
                  <Button type="link">停止</Button>
                </Popconfirm>
              ) : (
                <Popconfirm title="启动任务" onConfirm={() => record.id && startMutation.mutate(record.id, { onSuccess: () => message.success('已启动') })}>
                  <Button type="link">启动</Button>
                </Popconfirm>
              )}
              <Button type="link" onClick={() => record.id && triggerMutation.mutate(record.id, { onSuccess: () => message.success('已触发') })}>触发</Button>
              <Popconfirm title="删除任务" description="删除后不可恢复" onConfirm={() => record.id && deleteMutation.mutate(record.id, { onSuccess: () => message.success('已删除') })}>
                <Button type="link" danger>删除</Button>
              </Popconfirm>
            </Space>
          ) }
        ]} />
      </Card>
      <Modal title="新增 / 编辑任务" open={open} width={760} onCancel={() => setOpen(false)} onOk={() => form.submit()}>
        <Form form={form} layout="vertical" onFinish={(values) => mutation.mutate(values, { onSuccess: () => setOpen(false) })} initialValues={{ jobGroup: 1, scheduleType: 'CRON', executorRouteStrategy: 'FIRST' }}>
          <Form.Item name="id" hidden><Input /></Form.Item>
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
