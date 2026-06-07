import { PlusOutlined, ReloadOutlined, SearchOutlined } from '@ant-design/icons';
import { Button, Card, Form, Input, Modal, Popconfirm, Select, Space, Table, Tag, Typography, message } from 'antd';
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { JobGroup, JobGroupListFilters, deleteGroup, getGroup, listGroups, saveGroup } from '../api/admin';
import { getErrorMessage } from '../lib/api-error';

function splitAddresses(value?: string) {
  return (value ?? '')
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean);
}

function collectOnlineAddresses(group: Pick<JobGroup, 'registryList' | 'addressList'>) {
  const registryAddresses = splitAddresses(group.registryList);
  if (registryAddresses.length > 0) {
    return registryAddresses;
  }
  return splitAddresses(group.addressList);
}

function renderAddressType(value?: number) {
  return value === 1 ? <Tag color="blue">手动录入</Tag> : <Tag color="green">自动注册</Tag>;
}

function renderAddressBlock(addresses: string[], emptyText: string, modeLabel?: string) {
  if (addresses.length === 0) {
    return <Typography.Text type="secondary">{emptyText}</Typography.Text>;
  }
  return (
    <Space direction="vertical" size={4}>
      {modeLabel ? <Tag>{modeLabel}</Tag> : null}
      {addresses.map((address) => (
        <Typography.Text copyable code key={address}>
          {address}
        </Typography.Text>
      ))}
    </Space>
  );
}

function renderOnlineSource(group: Pick<JobGroup, 'registryList' | 'addressList'>) {
  const registryAddresses = splitAddresses(group.registryList);
  if (registryAddresses.length > 0) {
    return <Tag color="green">当前在线来源：自动注册</Tag>;
  }
  const manualAddresses = splitAddresses(group.addressList);
  if (manualAddresses.length > 0) {
    return <Tag color="blue">当前在线来源：手动回退</Tag>;
  }
  return <Tag>当前无在线节点</Tag>;
}

export function toJobGroupPayload(values: JobGroup): JobGroup {
  return {
    id: values.id,
    appName: values.appName,
    title: values.title,
    addressType: values.addressType,
    addressList: values.addressList
  };
}

export function JobGroupsPage() {
  const [open, setOpen] = useState(false);
  const [editingGroup, setEditingGroup] = useState<JobGroup>();
  const [filters, setFilters] = useState<JobGroupListFilters>({});
  const [form] = Form.useForm<JobGroup>();
  const [filterForm] = Form.useForm<JobGroupListFilters>();
  const queryClient = useQueryClient();
  const { data = [] } = useQuery({ queryKey: ['groups', filters], queryFn: () => listGroups(filters) });
  const mutation = useMutation({
    mutationFn: saveGroup,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['groups'] });
      queryClient.invalidateQueries({ queryKey: ['job-groups', 'permission-options'] });
    },
    onError: (error) => message.error(getErrorMessage(error, '保存执行器失败'))
  });
  const loadGroupMutation = useMutation({
    mutationFn: getGroup,
    onError: (error) => message.error(getErrorMessage(error, '加载执行器详情失败'))
  });
  const deleteMutation = useMutation({
    mutationFn: deleteGroup,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['groups'] });
      queryClient.invalidateQueries({ queryKey: ['job-groups', 'permission-options'] });
    },
    onError: (error) => message.error(getErrorMessage(error, '删除执行器失败'))
  });
  const applyFilters = (values: JobGroupListFilters) => {
    setFilters({
      appName: values.appName?.trim() || undefined,
      title: values.title?.trim() || undefined
    });
  };
  const resetFilters = () => {
    filterForm.resetFields();
    setFilters({});
  };
  const openEditor = (group?: JobGroup) => {
    setEditingGroup(group);
    form.setFieldsValue(group ?? { appName: '', title: '', addressType: 0, addressList: '' });
    setOpen(true);
  };
  const openEditorByID = async (id: number) => {
    const group = await loadGroupMutation.mutateAsync(id);
    setEditingGroup(group);
    form.setFieldsValue(group);
    setOpen(true);
  };
  const closeEditor = () => {
    setOpen(false);
    setEditingGroup(undefined);
    form.resetFields();
  };

  return (
    <>
      <div className="page-title">
        <Typography.Title level={3}>执行器管理</Typography.Title>
        <Button icon={<PlusOutlined />} type="primary" onClick={() => openEditor()}>新增执行器</Button>
      </div>
      <Card>
        <Form form={filterForm} layout="inline" onFinish={applyFilters} className="table-toolbar">
          <Form.Item name="appName" label="AppName">
            <Input allowClear aria-label="搜索 AppName" placeholder="AppName" />
          </Form.Item>
          <Form.Item name="title" label="名称">
            <Input allowClear aria-label="搜索执行器名称" placeholder="执行器名称" />
          </Form.Item>
          <Form.Item>
            <Space>
              <Button icon={<SearchOutlined />} type="primary" htmlType="submit">搜索</Button>
              <Button icon={<ReloadOutlined />} onClick={resetFilters}>重置</Button>
            </Space>
          </Form.Item>
        </Form>
        <Table rowKey="id" dataSource={data} columns={[
          { title: 'ID', dataIndex: 'id', width: 80 },
          { title: 'AppName', dataIndex: 'appName' },
          { title: '名称', dataIndex: 'title' },
          { title: '地址类型', dataIndex: 'addressType', render: (value: number) => renderAddressType(value) },
          {
            title: '地址摘要',
            render: (_, record) => {
              const registryAddresses = splitAddresses(record.registryList);
              const manualAddresses = splitAddresses(record.addressList);
              const onlineAddresses = collectOnlineAddresses(record);
              return (
                <Space direction="vertical" size={4}>
                  <Typography.Text>{`注册 ${registryAddresses.length} / 手动 ${manualAddresses.length}`}</Typography.Text>
                  <Typography.Text type="secondary">
                    {onlineAddresses.length > 0
                      ? record.registryList
                        ? `当前可用 ${onlineAddresses.length} 个自动注册节点`
                        : `当前回退 ${onlineAddresses.length} 个手动地址`
                      : record.addressType === 1
                        ? '当前以手动地址为主，但没有可用在线节点'
                        : '当前以自动注册为主，但没有可用在线节点'}
                  </Typography.Text>
                </Space>
              );
            }
          },
          {
            title: '在线节点',
            render: (_, record) => {
              const addresses = collectOnlineAddresses(record);
              if (addresses.length === 0) {
                return (
                  <Space direction="vertical" size={4}>
                    <Tag>离线</Tag>
                    <Typography.Text type="secondary">当前没有可用在线节点</Typography.Text>
                  </Space>
                );
              }
              return (
                <Space direction="vertical" size={4}>
                  <Space wrap>
                    <Tag color="green">{addresses.length} 节点在线</Tag>
                    <Tag>{record.registryList ? '注册节点' : '手动回退'}</Tag>
                  </Space>
                  {renderOnlineSource(record)}
                  {addresses.map((address) => (
                    <Typography.Text copyable code key={address}>
                      {address}
                    </Typography.Text>
                  ))}
                </Space>
              );
            }
          },
          {
            title: '注册地址',
            render: (_, record) => renderAddressBlock(splitAddresses(record.registryList), '无注册节点', '自动注册')
          },
          {
            title: '手动地址',
            render: (_, record) => renderAddressBlock(splitAddresses(record.addressList), '无手动地址', '手动录入')
          },
          {
            title: '创建 / 更新',
            render: (_, record) => (
              <Space direction="vertical" size={4}>
                <Typography.Text type="secondary">{record.createdAt || '-'}</Typography.Text>
                <Typography.Text type="secondary">{record.updatedAt || '-'}</Typography.Text>
              </Space>
            )
          },
          { title: '操作', render: (_, record) => (
            <Space>
              <Button type="link" loading={loadGroupMutation.isPending && loadGroupMutation.variables === record.id} onClick={() => record.id && openEditorByID(record.id)}>编辑</Button>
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
        onCancel={closeEditor}
        onOk={() => form.submit()}
        confirmLoading={mutation.isPending || loadGroupMutation.isPending}
        okButtonProps={{ 'data-testid': 'group-editor-submit' }}
      >
        <Form form={form} layout="vertical" onFinish={(values) => mutation.mutate(toJobGroupPayload(values), { onSuccess: () => {
          message.success('已保存');
          closeEditor();
        } })}>
          <Form.Item name="id" hidden><Input /></Form.Item>
          {editingGroup?.id ? (
            <Form.Item label="当前节点概览">
              <Space direction="vertical" size={8} style={{ width: '100%' }}>
                <Space wrap>
                  {renderAddressType(editingGroup.addressType)}
                  {(() => {
                    const addresses = collectOnlineAddresses(editingGroup);
                    return addresses.length > 0 ? <Tag color="green">{addresses.length} 节点在线</Tag> : <Tag>离线</Tag>;
                  })()}
                  {renderOnlineSource(editingGroup)}
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text>{editingGroup.title || '未配置执行器名称'}</Typography.Text>
                  <Typography.Text type="secondary">{`AppName: ${editingGroup.appName || '未配置'}`}</Typography.Text>
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">
                    {(() => {
                      const registryAddresses = splitAddresses(editingGroup.registryList);
                      const manualAddresses = splitAddresses(editingGroup.addressList);
                      const onlineAddresses = collectOnlineAddresses(editingGroup);
                      if (onlineAddresses.length > 0) {
                        return editingGroup.registryList
                          ? `注册 ${registryAddresses.length} / 手动 ${manualAddresses.length}，当前可用 ${onlineAddresses.length} 个自动注册节点`
                          : `注册 ${registryAddresses.length} / 手动 ${manualAddresses.length}，当前回退 ${onlineAddresses.length} 个手动地址`;
                      }
                      return `注册 ${registryAddresses.length} / 手动 ${manualAddresses.length}，当前无可用在线节点`;
                    })()}
                  </Typography.Text>
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">注册地址</Typography.Text>
                  {renderAddressBlock(splitAddresses(editingGroup.registryList), '无注册节点')}
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">手动地址</Typography.Text>
                  {renderAddressBlock(splitAddresses(editingGroup.addressList), '无手动地址')}
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">{`创建时间：${editingGroup.createdAt || '-'}`}</Typography.Text>
                  <Typography.Text type="secondary">{`更新时间：${editingGroup.updatedAt || '-'}`}</Typography.Text>
                </Space>
              </Space>
            </Form.Item>
          ) : null}
          <Form.Item name="appName" label="AppName" rules={[{ required: true }]}><Input data-testid="group-editor-appname" /></Form.Item>
          <Form.Item name="title" label="执行器名称" rules={[{ required: true }]}><Input data-testid="group-editor-title" /></Form.Item>
          <Form.Item name="addressType" label="地址类型" rules={[{ required: true }]}>
            <Select
              options={[
                { value: 0, label: '自动注册' },
                { value: 1, label: '手动录入' }
              ]}
            />
          </Form.Item>
          <Form.Item extra="多个地址使用逗号分隔；当没有注册节点在线时，会回退使用这里的手动地址。" name="addressList" label="手动地址">
            <Input.TextArea data-testid="group-editor-address-list" />
          </Form.Item>
        </Form>
      </Modal>
    </>
  );
}
