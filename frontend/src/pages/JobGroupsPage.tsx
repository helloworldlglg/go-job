import { PlusOutlined } from '@ant-design/icons';
import { Button, Card, Form, Input, Modal, Popconfirm, Space, Table, Typography, message } from 'antd';
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { JobGroup, deleteGroup, listGroups, saveGroup } from '../api/admin';

export function JobGroupsPage() {
  const [open, setOpen] = useState(false);
  const [form] = Form.useForm<JobGroup>();
  const queryClient = useQueryClient();
  const { data = [] } = useQuery({ queryKey: ['groups'], queryFn: listGroups });
  const mutation = useMutation({ mutationFn: saveGroup, onSuccess: () => queryClient.invalidateQueries({ queryKey: ['groups'] }) });
  const deleteMutation = useMutation({ mutationFn: deleteGroup, onSuccess: () => queryClient.invalidateQueries({ queryKey: ['groups'] }) });
  const openEditor = (group?: JobGroup) => {
    form.setFieldsValue(group ?? { appName: '', title: '', addressType: 0, addressList: '' });
    setOpen(true);
  };

  return (
    <>
      <div className="page-title">
        <Typography.Title level={3}>执行器管理</Typography.Title>
        <Button icon={<PlusOutlined />} type="primary" onClick={() => openEditor()}>新增执行器</Button>
      </div>
      <Card>
        <Table rowKey="id" dataSource={data} columns={[
          { title: 'AppName', dataIndex: 'appName' },
          { title: '名称', dataIndex: 'title' },
          { title: '地址类型', dataIndex: 'addressType' },
          { title: '注册地址', dataIndex: 'registryList' },
          { title: '手动地址', dataIndex: 'addressList' },
          { title: '操作', render: (_, record) => (
            <Space>
              <Button type="link" onClick={() => openEditor(record)}>编辑</Button>
              <Popconfirm title="删除执行器" description="删除后不可恢复" onConfirm={() => record.id && deleteMutation.mutate(record.id, { onSuccess: () => message.success('已删除') })}>
                <Button type="link" danger>删除</Button>
              </Popconfirm>
            </Space>
          ) }
        ]} />
      </Card>
      <Modal
        title="新增 / 编辑执行器"
        open={open}
        onCancel={() => setOpen(false)}
        onOk={() => form.submit()}
      >
        <Form form={form} layout="vertical" onFinish={(values) => mutation.mutate(values, { onSuccess: () => setOpen(false) })}>
          <Form.Item name="id" hidden><Input /></Form.Item>
          <Form.Item name="appName" label="AppName" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="title" label="执行器名称" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="addressList" label="手动地址"><Input.TextArea /></Form.Item>
        </Form>
      </Modal>
    </>
  );
}
