import { PlusOutlined } from '@ant-design/icons';
import { Button, Card, Form, Input, InputNumber, Modal, Popconfirm, Space, Table, Tag, Typography, message } from 'antd';
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { User, deleteUser, listUsers, saveUser } from '../api/admin';

export function UsersPage() {
  const [open, setOpen] = useState(false);
  const [editingUser, setEditingUser] = useState<User>();
  const [form] = Form.useForm<User>();
  const queryClient = useQueryClient();
  const { data = [] } = useQuery({ queryKey: ['users'], queryFn: listUsers });
  const mutation = useMutation({ mutationFn: saveUser, onSuccess: () => queryClient.invalidateQueries({ queryKey: ['users'] }) });
  const deleteMutation = useMutation({ mutationFn: deleteUser, onSuccess: () => queryClient.invalidateQueries({ queryKey: ['users'] }) });
  const openEditor = (user?: User) => {
    setEditingUser(user);
    form.setFieldsValue(user ? { ...user, password: '' } : { username: '', password: '', role: 0, permission: '' });
    setOpen(true);
  };
  const closeEditor = () => {
    setOpen(false);
    setEditingUser(undefined);
    form.resetFields();
  };
  return (
    <>
      <div className="page-title">
        <Typography.Title level={3}>用户权限</Typography.Title>
        <Button icon={<PlusOutlined />} type="primary" onClick={() => openEditor()}>新增用户</Button>
      </div>
      <Card>
        <Table rowKey="username" dataSource={data} columns={[
          { title: '用户名', dataIndex: 'username' },
          { title: '角色', dataIndex: 'role', render: (role: number) => role === 1 ? <Tag color="blue">管理员</Tag> : <Tag>普通用户</Tag> },
          { title: '执行器权限', dataIndex: 'permission' },
          {
            title: '操作',
            render: (_, record) => (
              <Space>
                <Button type="link" onClick={() => openEditor(record)}>编辑</Button>
                <Popconfirm title="删除用户" description="删除后不可恢复" onConfirm={() => record.id && deleteMutation.mutate(record.id, { onSuccess: () => message.success('已删除') })}>
                  <Button type="link" danger>删除</Button>
                </Popconfirm>
              </Space>
            )
          }
        ]} />
      </Card>
      <Modal title={editingUser ? '编辑用户' : '新增用户'} open={open} onCancel={closeEditor} onOk={() => form.submit()}>
        <Form form={form} layout="vertical" onFinish={(values) => mutation.mutate(values, { onSuccess: closeEditor })} initialValues={{ role: 0, permission: '' }}>
          <Form.Item name="id" hidden><Input /></Form.Item>
          <Form.Item name="username" label="用户名" rules={[{ required: true }]}><Input disabled={Boolean(editingUser)} /></Form.Item>
          <Form.Item
            name="password"
            label={editingUser ? '重置密码' : '初始密码'}
            rules={editingUser ? [{ min: 8 }] : [{ required: true, min: 8 }]}
          >
            <Input.Password placeholder={editingUser ? '留空则不修改密码' : undefined} />
          </Form.Item>
          <Form.Item name="role" label="角色"><InputNumber min={0} max={1} /></Form.Item>
          <Form.Item name="permission" label="执行器权限"><Input placeholder="逗号分隔的执行器 ID，空表示不限制" /></Form.Item>
        </Form>
      </Modal>
    </>
  );
}
