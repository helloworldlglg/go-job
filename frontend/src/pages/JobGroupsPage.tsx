import { PlusOutlined } from '@ant-design/icons';
import { Button, Card, Form, Input, Modal, Table, Typography } from 'antd';
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { JobGroup, listGroups, saveGroup } from '../api/admin';

export function JobGroupsPage() {
  const [open, setOpen] = useState(false);
  const [form] = Form.useForm<JobGroup>();
  const queryClient = useQueryClient();
  const { data = [] } = useQuery({ queryKey: ['groups'], queryFn: listGroups });
  const mutation = useMutation({ mutationFn: saveGroup, onSuccess: () => queryClient.invalidateQueries({ queryKey: ['groups'] }) });

  return (
    <>
      <div className="page-title">
        <Typography.Title level={3}>执行器管理</Typography.Title>
        <Button icon={<PlusOutlined />} type="primary" onClick={() => setOpen(true)}>新增执行器</Button>
      </div>
      <Card>
        <Table rowKey="id" dataSource={data} columns={[
          { title: 'AppName', dataIndex: 'appName' },
          { title: '名称', dataIndex: 'title' },
          { title: '地址类型', dataIndex: 'addressType' },
          { title: '注册地址', dataIndex: 'registryList' },
          { title: '手动地址', dataIndex: 'addressList' }
        ]} />
      </Card>
      <Modal
        title="新增执行器"
        open={open}
        onCancel={() => setOpen(false)}
        onOk={() => form.submit()}
      >
        <Form form={form} layout="vertical" onFinish={(values) => mutation.mutate(values, { onSuccess: () => setOpen(false) })}>
          <Form.Item name="appName" label="AppName" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="title" label="执行器名称" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="addressList" label="手动地址"><Input.TextArea /></Form.Item>
        </Form>
      </Modal>
    </>
  );
}
