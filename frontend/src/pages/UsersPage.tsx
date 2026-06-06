import { Card, Table, Typography } from 'antd';

export function UsersPage() {
  return (
    <>
      <Typography.Title level={3}>用户权限</Typography.Title>
      <Card>
        <Table rowKey="username" dataSource={[{ username: 'admin', role: '管理员', permission: '全部执行器' }]} columns={[
          { title: '用户名', dataIndex: 'username' },
          { title: '角色', dataIndex: 'role' },
          { title: '执行器权限', dataIndex: 'permission' }
        ]} />
      </Card>
    </>
  );
}
