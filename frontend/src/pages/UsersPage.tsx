import { PlusOutlined } from '@ant-design/icons';
import { Button, Card, Form, Input, InputNumber, Modal, Table, Tag, Typography } from 'antd';
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { User, listUsers, saveUser } from '../api/admin';

export function UsersPage() {
  const [open, setOpen] = useState(false);
  const [form] = Form.useForm<User>();
  const queryClient = useQueryClient();
  const { data = [] } = useQuery({ queryKey: ['users'], queryFn: listUsers });
  const mutation = useMutation({ mutationFn: saveUser, onSuccess: () => queryClient.invalidateQueries({ queryKey: ['users'] }) });
  return (
    <>
      <div className="page-title">
        <Typography.Title level={3}>用户权限</Typography.Title>
        <Button icon={<PlusOutlined />} type="primary" onClick={() => setOpen(true)}>新增用户</Button>
      </div>
      <Card>
        <Table rowKey="username" dataSource={data} columns={[
          { title: '用户名', dataIndex: 'username' },
          { title: '角色', dataIndex: 'role', render: (role: number) => role === 1 ? <Tag color="blue">管理员</Tag> : <Tag>普通用户</Tag> },
          { title: '执行器权限', dataIndex: 'permission' }
        ]} />
      </Card>
      <Modal title="新增用户" open={open} onCancel={() => setOpen(false)} onOk={() => form.submit()}>
        <Form form={form} layout="vertical" onFinish={(values) => mutation.mutate(values, { onSuccess: () => setOpen(false) })} initialValues={{ role: 0, permission: '' }}>
          <Form.Item name="username" label="用户名" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="password" label="初始密码" rules={[{ required: true, min: 8 }]}><Input.Password /></Form.Item>
          <Form.Item name="role" label="角色"><InputNumber min={0} max={1} /></Form.Item>
          <Form.Item name="permission" label="执行器权限"><Input placeholder="逗号分隔的执行器 ID，空表示不限制" /></Form.Item>
        </Form>
      </Modal>
    </>
  );
}
