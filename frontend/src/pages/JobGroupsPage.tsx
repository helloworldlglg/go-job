import { PlusOutlined, ReloadOutlined, SearchOutlined } from '@ant-design/icons';
import { Button, Card, Form, Input, Modal, Popconfirm, Select, Space, Table, Tag, Typography, message } from 'antd';
import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { JobGroup, JobGroupListFilters, deleteGroup, getGroup, listGroups, saveGroup } from '../api/admin';
import { getErrorMessage } from '../lib/api-error';
import { useLocaleText } from '../locales';
import { useAuthStore } from '../stores/auth';
import { PageHeader } from '../components/PageHeader';
import { buildEmptyTableLocale } from '../components/EmptyTableLocale';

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

function renderAddressType(value: number | undefined, manualEntryLabel: string, autoRegistryLabel: string) {
  return value === 1 ? <Tag color="blue">{manualEntryLabel}</Tag> : <Tag color="green">{autoRegistryLabel}</Tag>;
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

function renderOnlineSource(
  group: Pick<JobGroup, 'registryList' | 'addressList'>,
  labels: { auto: string; manual: string; empty: string }
) {
  const registryAddresses = splitAddresses(group.registryList);
  if (registryAddresses.length > 0) {
    return <Tag color="green">{labels.auto}</Tag>;
  }
  const manualAddresses = splitAddresses(group.addressList);
  if (manualAddresses.length > 0) {
    return <Tag color="blue">{labels.manual}</Tag>;
  }
  return <Tag>{labels.empty}</Tag>;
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
  const t = useLocaleText();
  const role = useAuthStore((state) => state.user?.role);
  const isAdmin = role === 1;
  const [open, setOpen] = useState(false);
  const [editingGroup, setEditingGroup] = useState<JobGroup>();
  const [filters, setFilters] = useState<JobGroupListFilters>({});
  const [form] = Form.useForm<JobGroup>();
  const [filterForm] = Form.useForm<JobGroupListFilters>();
  const queryClient = useQueryClient();
  const { data = [] } = useQuery({ queryKey: ['groups', filters], queryFn: () => listGroups(filters) });
  const onlineCount = data.filter((group) => collectOnlineAddresses(group).length > 0).length;
  const registryOnlineCount = data.filter((group) => splitAddresses(group.registryList).length > 0).length;
  const manualFallbackCount = data.filter((group) => splitAddresses(group.registryList).length === 0 && splitAddresses(group.addressList).length > 0).length;
  const mutation = useMutation({
    mutationFn: saveGroup,
    onSuccess: (result) => {
      queryClient.invalidateQueries({ queryKey: ['groups'] });
      queryClient.invalidateQueries({ queryKey: ['job-groups', 'permission-options'] });
      message.success(result.summary || t.saveSuccess);
      closeEditor();
    },
    onError: (error) => message.error(getErrorMessage(error, t.saveExecutorFailed))
  });
  const loadGroupMutation = useMutation({
    mutationFn: getGroup,
    onError: (error) => message.error(getErrorMessage(error, t.loadExecutorDetailFailed))
  });
  const deleteMutation = useMutation({
    mutationFn: deleteGroup,
    onSuccess: (result) => {
      queryClient.invalidateQueries({ queryKey: ['groups'] });
      queryClient.invalidateQueries({ queryKey: ['job-groups', 'permission-options'] });
      message.success(result.summary || t.deleteSuccess);
    },
    onError: (error) => message.error(getErrorMessage(error, t.deleteExecutorFailed))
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
      <PageHeader
        title={t.executorsPageTitle}
        breadcrumbs={[{ key: 'home', title: t.breadcrumbHome }, { key: 'executors', title: t.executorsPageTitle }]}
        extra={isAdmin ? <Button icon={<PlusOutlined />} type="primary" onClick={() => openEditor()}>{t.createExecutor}</Button> : null}
      />
      <Card>
        <Form form={filterForm} layout="inline" onFinish={applyFilters} className="table-toolbar">
          <Form.Item name="appName" label={t.appNameLabel}>
            <Input allowClear aria-label={t.appNameLabel} placeholder={t.appNameLabel} />
          </Form.Item>
          <Form.Item name="title" label={t.nameLabel}>
            <Input allowClear aria-label={t.executorName} placeholder={t.executorName} />
          </Form.Item>
          <Form.Item>
            <Space>
              <Button icon={<SearchOutlined />} type="primary" htmlType="submit">{t.search}</Button>
              <Button icon={<ReloadOutlined />} onClick={resetFilters}>{t.reset}</Button>
            </Space>
          </Form.Item>
        </Form>
        <Space direction="vertical" size={4} style={{ marginBottom: 16 }}>
          <Typography.Text type="secondary">
            {data.length > 0 ? t.matchedExecutorsCoverage(data.length) : t.totalExecutors(0)}
          </Typography.Text>
          <Typography.Text type="secondary">
            {t.onlineExecutorSummary(onlineCount, data.length)}
          </Typography.Text>
          <Typography.Text type="secondary">
            {t.autoManualSummary(registryOnlineCount, manualFallbackCount)}
          </Typography.Text>
        </Space>
        <Table rowKey="id" dataSource={data} pagination={{ pageSize: 10, showSizeChanger: true }} locale={buildEmptyTableLocale(t.noExecutorsData)} columns={[
          { title: 'ID', dataIndex: 'id', width: 80 },
          { title: t.appNameLabel, dataIndex: 'appName' },
          { title: t.nameLabel, dataIndex: 'title' },
          { title: t.addressType, dataIndex: 'addressType', render: (value: number) => renderAddressType(value, t.manualEntry, t.autoRegistry) },
          {
            title: t.addressSummary,
            render: (_, record) => {
              const registryAddresses = splitAddresses(record.registryList);
              const manualAddresses = splitAddresses(record.addressList);
              const onlineAddresses = collectOnlineAddresses(record);
              return (
                <Space direction="vertical" size={4}>
                  <Typography.Text>{t.registeredManualCount(registryAddresses.length, manualAddresses.length)}</Typography.Text>
                  <Typography.Text type="secondary">
                    {onlineAddresses.length > 0
                      ? record.registryList
                        ? t.availableAutoRegisteredNodes(onlineAddresses.length)
                        : t.fallbackManualAddresses(onlineAddresses.length)
                      : record.addressType === 1
                        ? t.manualPrimaryNoOnlineNode
                        : t.autoPrimaryNoOnlineNode}
                  </Typography.Text>
                </Space>
              );
            }
          },
          {
            title: t.onlineNodes,
            render: (_, record) => {
              const addresses = collectOnlineAddresses(record);
              if (addresses.length === 0) {
                return (
                  <Space direction="vertical" size={4}>
                    <Tag>{t.executorOffline}</Tag>
                    <Typography.Text type="secondary">{t.noAvailableOnlineNode}</Typography.Text>
                  </Space>
                );
              }
              return (
                <Space direction="vertical" size={4}>
                  <Space wrap>
                    <Tag color="green">{t.nodeOnline(addresses.length)}</Tag>
                    <Tag>{record.registryList ? t.registryNode : t.manualFallback}</Tag>
                  </Space>
                  {renderOnlineSource(record, { auto: t.onlineSourceAuto, manual: t.onlineSourceManual, empty: t.noOnlineNode })}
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
            title: t.registryAddress,
            render: (_, record) => renderAddressBlock(splitAddresses(record.registryList), t.noRegistryNode, t.autoRegistry)
          },
          {
            title: t.manualAddress,
            render: (_, record) => renderAddressBlock(splitAddresses(record.addressList), t.noManualAddress, t.manualEntry)
          },
          {
            title: t.createdUpdated,
            render: (_, record) => (
              <Space direction="vertical" size={4}>
                <Typography.Text type="secondary">{record.createdAt || '-'}</Typography.Text>
                <Typography.Text type="secondary">{record.updatedAt || '-'}</Typography.Text>
              </Space>
            )
          },
          { title: t.actions, render: (_, record) => (
            <Space>
              {isAdmin ? (
                <>
                  <Button type="link" loading={loadGroupMutation.isPending && loadGroupMutation.variables === record.id} onClick={() => record.id && openEditorByID(record.id)}>{t.edit}</Button>
                  <Popconfirm title={t.delete} description={t.deleteIrreversible} onConfirm={() => record.id && deleteMutation.mutate(record.id)}>
                    <Button type="link" danger>{t.delete}</Button>
                  </Popconfirm>
                </>
              ) : null}
            </Space>
          ) }
        ]} />
      </Card>
      {isAdmin ? (
        <Modal
          title={t.executorEditorTitle}
          open={open}
          onCancel={closeEditor}
          onOk={() => form.submit()}
          confirmLoading={mutation.isPending || loadGroupMutation.isPending}
          okButtonProps={{ 'data-testid': 'group-editor-submit' }}
        >
          <Form form={form} layout="vertical" onFinish={(values) => mutation.mutate(toJobGroupPayload(values))}>
          <Form.Item name="id" hidden><Input /></Form.Item>
          {editingGroup?.id ? (
            <Form.Item label={t.currentNodeOverview}>
              <Space direction="vertical" size={8} style={{ width: '100%' }}>
                <Space wrap>
                  {renderAddressType(editingGroup.addressType, t.manualEntry, t.autoRegistry)}
                  {(() => {
                    const addresses = collectOnlineAddresses(editingGroup);
                    return addresses.length > 0 ? <Tag color="green">{t.nodeOnline(addresses.length)}</Tag> : <Tag>{t.executorOffline}</Tag>;
                  })()}
                  {renderOnlineSource(editingGroup, { auto: t.onlineSourceAuto, manual: t.onlineSourceManual, empty: t.noOnlineNode })}
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text>{editingGroup.title || t.unconfiguredExecutorName}</Typography.Text>
                  <Typography.Text type="secondary">{t.appNameText(editingGroup.appName || t.unconfiguredAppName)}</Typography.Text>
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">
                    {(() => {
                      const registryAddresses = splitAddresses(editingGroup.registryList);
                      const manualAddresses = splitAddresses(editingGroup.addressList);
                      const onlineAddresses = collectOnlineAddresses(editingGroup);
                      if (onlineAddresses.length > 0) {
                        return editingGroup.registryList
                          ? `${t.registeredManualCount(registryAddresses.length, manualAddresses.length)}，${t.availableAutoRegisteredNodes(onlineAddresses.length)}`
                          : `${t.registeredManualCount(registryAddresses.length, manualAddresses.length)}，${t.fallbackManualAddresses(onlineAddresses.length)}`;
                      }
                      return t.noAvailableOnlineNodeSummary(registryAddresses.length, manualAddresses.length);
                    })()}
                  </Typography.Text>
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">{t.registryAddress}</Typography.Text>
                  {renderAddressBlock(splitAddresses(editingGroup.registryList), t.noRegistryNode)}
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">{t.manualAddress}</Typography.Text>
                  {renderAddressBlock(splitAddresses(editingGroup.addressList), t.noManualAddress)}
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">{`${t.createdTime}：${editingGroup.createdAt || '-'}`}</Typography.Text>
                  <Typography.Text type="secondary">{`${t.updatedTime}：${editingGroup.updatedAt || '-'}`}</Typography.Text>
                </Space>
              </Space>
            </Form.Item>
          ) : null}
          <Form.Item name="appName" label={t.appNameLabel} rules={[{ required: true }]}><Input data-testid="group-editor-appname" /></Form.Item>
          <Form.Item name="title" label={t.executorName} rules={[{ required: true }]}><Input data-testid="group-editor-title" /></Form.Item>
          <Form.Item name="addressType" label={t.addressType} rules={[{ required: true }]}>
            <Select
              options={[
                { value: 0, label: t.autoRegistry },
                { value: 1, label: t.manualEntry }
              ]}
            />
          </Form.Item>
          <Form.Item extra={t.addressListHelp} name="addressList" label={t.manualAddress}>
            <Input.TextArea data-testid="group-editor-address-list" />
          </Form.Item>
          </Form>
        </Modal>
      ) : null}
    </>
  );
}
