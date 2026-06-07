import { CodeOutlined, PlusOutlined } from '@ant-design/icons';
import { Button, Card, Collapse, Drawer, Form, Input, InputNumber, Modal, Popconfirm, Select, Space, Switch, Table, Tag, Typography, message } from 'antd';
import { useEffect, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { JobGlue, JobInfo, JobListFilters, deleteJob, getJob, getJobGlue, getLog, getRollingLog, listGroups, listJobGlueHistory, listJobs, listLogs, previewNextTriggerTimes, saveJob, saveJobGlue, startJob, stopJob, streamRollingLog, triggerJob, type JobLog, type RollingLog, type TriggerJobResult } from '../api/admin';
import { LogMessageBlock } from '../components/LogMessageBlock';
import { getErrorMessage } from '../lib/api-error';
import { useLocaleText } from '../locales';

const jobDefaults: Partial<JobInfo> = {
  jobGroup: 1,
  scheduleType: 'CRON',
  scheduleConf: '',
  misfireStrategy: 'DO_NOTHING',
  executorRouteStrategy: 'FIRST',
  executorBlockStrategy: 'SERIAL_EXECUTION',
  executorTimeout: 0,
  executorFailRetryCount: 0,
  glueType: 'BEAN',
  glueSource: '',
  glueRemark: 'GLUE代码初始化',
  jobDesc: '',
  author: '',
  executorHandler: '',
  executorParam: '',
  alarmEmail: '',
  childJobId: ''
};

const glueTemplates: Record<string, string> = {
  GLUE_GROOVY: `package com.xxl.job.service.handler;

import com.xxl.job.core.context.XxlJobHelper;
import com.xxl.job.core.handler.IJobHandler;

public class DemoGlueJobHandler extends IJobHandler {

  @Override
  public void execute() throws Exception {
    XxlJobHelper.log("XXL-JOB, Hello World.");
  }

}
`,
  GLUE_SHELL: `#!/bin/bash
echo "xxl-job: hello shell"

echo "脚本位置: $0"
echo "任务参数: $1"
echo "分片序号 = $2"
echo "分片总数 = $3"

echo "Good bye!"
exit 0
`,
  GLUE_PYTHON: `#!/usr/bin/python
# -*- coding: UTF-8 -*-
import sys

print("xxl-job: hello python")
print("脚本位置:", sys.argv[0])
print("任务参数:", sys.argv[1])
print("分片序号:", sys.argv[2])
print("分片总数:", sys.argv[3])
print("Good bye!")
exit(0)
`,
  GLUE_PYTHON2: `#!/usr/bin/python
# -*- coding: UTF-8 -*-
import sys

print "xxl-job: hello python"
print "脚本位置:", sys.argv[0]
print "任务参数:", sys.argv[1]
print "分片序号:", sys.argv[2]
print "分片总数:", sys.argv[3]
print "Good bye!"
exit(0)
`,
  GLUE_PHP: `<?php

echo "xxl-job: hello php\\n";
echo "脚本位置: $argv[0]\\n";
echo "任务参数: $argv[1]\\n";
echo "分片序号 = $argv[2]\\n";
echo "分片总数 = $argv[3]\\n";
echo "Good bye!\\n";
exit(0);

?>
`,
  GLUE_NODEJS: `#!/usr/bin/env node
console.log("xxl-job: hello nodejs")

var arguments = process.argv

console.log("脚本位置: " + arguments[1])
console.log("任务参数: " + arguments[2])
console.log("分片序号: " + arguments[3])
console.log("分片总数: " + arguments[4])
console.log("Good bye!")
process.exit(0)
`,
  GLUE_POWERSHELL: `Write-Host "xxl-job: hello powershell"

Write-Host "脚本位置: " $MyInvocation.MyCommand.Definition
Write-Host "任务参数: "
  if ($args.Count -gt 2) { $args[0..($args.Count-3)] }
Write-Host "分片序号: " $args[$args.Count-2]
Write-Host "分片总数: " $args[$args.Count-1]
`
};

function resolveGlueSource(glueType?: string) {
  if (!glueType || glueType === 'BEAN') {
    return '';
  }
  return glueTemplates[glueType] ?? '';
}

function renderJobStatus(value?: number) {
  return value === 1 ? <Tag color="green">运行中</Tag> : <Tag>已停止</Tag>;
}

function formatTriggerEpoch(value?: number) {
  if (!value || value <= 0) {
    return '-';
  }
  return new Date(value).toLocaleString();
}

function isLogFinished(log?: Pick<JobLog, 'triggerCode' | 'handleCode'>) {
  if (!log) {
    return false;
  }
  return log.triggerCode !== 200 || log.handleCode !== 0;
}

function splitAddresses(value?: string) {
  return (value ?? '')
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean);
}

function renderTriggerStatus(status?: string) {
  switch (status) {
    case 'handled':
      return '触发完成';
    case 'broadcast_handled':
      return '广播触发完成';
    case 'failed':
      return '触发失败';
    case 'no_executor':
      return '未找到可用执行器';
    case 'triggered':
      return '已创建触发';
    default:
      return status || '未知状态';
  }
}

export function JobsPage() {
  const t = useLocaleText();
  const [open, setOpen] = useState(false);
  const [triggerJobRecord, setTriggerJobRecord] = useState<JobInfo | null>(null);
  const [glueJob, setGlueJob] = useState<JobInfo | null>(null);
  const [editingJob, setEditingJob] = useState<JobInfo | null>(null);
  const [filters, setFilters] = useState<JobListFilters>({});
  const [nextTriggerTimes, setNextTriggerTimes] = useState<string[]>([]);
  const [selectedLogId, setSelectedLogId] = useState<number>();
  const [selectedLog, setSelectedLog] = useState<JobLog>();
  const [logChunks, setLogChunks] = useState<RollingLog[]>([]);
  const [followLive, setFollowLive] = useState(false);
  const [form] = Form.useForm<JobInfo>();
  const [searchForm] = Form.useForm<JobListFilters>();
  const [triggerForm] = Form.useForm<{ executorParam?: string; addressList?: string }>();
  const [glueForm] = Form.useForm<Pick<JobGlue, 'glueType' | 'glueSource' | 'glueRemark'>>();
  const eventSourceRef = useRef<EventSource>();
  const queryClient = useQueryClient();
  const { data = [] } = useQuery({ queryKey: ['jobs', filters], queryFn: () => listJobs(filters) });
  const { data: groups = [] } = useQuery({ queryKey: ['job-groups', 'job-options'], queryFn: () => listGroups() });
  const glueJobID = glueJob?.id ?? 0;
  const { data: glue } = useQuery({ queryKey: ['jobGlue', glueJobID], queryFn: () => getJobGlue(glueJobID), enabled: glueJobID > 0 });
  const { data: glueHistory = [] } = useQuery({ queryKey: ['jobGlueHistory', glueJobID], queryFn: () => listJobGlueHistory(glueJobID), enabled: glueJobID > 0 });
  const mutation = useMutation({
    mutationFn: saveJob,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['jobs'] }),
    onError: (error) => message.error(getErrorMessage(error, '保存任务失败'))
  });
  const loadJobMutation = useMutation({
    mutationFn: getJob,
    onError: (error) => message.error(getErrorMessage(error, '加载任务详情失败'))
  });
  const glueMutation = useMutation({
    mutationFn: (values: Pick<JobGlue, 'glueType' | 'glueSource' | 'glueRemark'>) => saveJobGlue(glueJobID, values),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['jobs'] });
      queryClient.invalidateQueries({ queryKey: ['jobGlue', glueJobID] });
      queryClient.invalidateQueries({ queryKey: ['jobGlueHistory', glueJobID] });
    },
    onError: (error) => message.error(getErrorMessage(error, '保存 GLUE 源码失败'))
  });
  const deleteMutation = useMutation({
    mutationFn: deleteJob,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['jobs'] }),
    onError: (error) => message.error(getErrorMessage(error, '删除任务失败'))
  });
  const startMutation = useMutation({
    mutationFn: startJob,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['jobs'] }),
    onError: (error) => message.error(getErrorMessage(error, '启动任务失败'))
  });
  const stopMutation = useMutation({
    mutationFn: stopJob,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['jobs'] }),
    onError: (error) => message.error(getErrorMessage(error, '停止任务失败'))
  });
  const triggerMutation = useMutation({
    mutationFn: ({ id, payload }: { id: number; payload?: { executorParam?: string; addressList?: string } }) => triggerJob(id, payload),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['logs'] });
      queryClient.invalidateQueries({ queryKey: ['reports'] });
    },
    onError: (error) => message.error(getErrorMessage(error, '触发任务失败'))
  });
  const previewMutation = useMutation({
    mutationFn: ({ scheduleType, scheduleConf }: { scheduleType: string; scheduleConf: string }) => previewNextTriggerTimes(scheduleType, scheduleConf),
    onSuccess: (times) => setNextTriggerTimes(times),
    onError: (error) => {
      setNextTriggerTimes([]);
      message.error(getErrorMessage(error, t.triggerPreviewFailed));
    }
  });
  const openLogMutation = useMutation({
    mutationFn: async (id: number) => {
      const detail = await getLog(id);
      const firstChunk = await getRollingLog(id, 1);
      return { detail, firstChunk };
    },
    onSuccess: ({ detail, firstChunk }, id) => {
      setSelectedLogId(id);
      setSelectedLog(detail);
      setLogChunks([firstChunk]);
      setFollowLive(false);
    },
    onError: (error) => {
      setSelectedLogId(undefined);
      setSelectedLog(undefined);
      setLogChunks([]);
      message.error(getErrorMessage(error, '加载日志详情失败'));
    }
  });
  const rollingLog = useMutation({
    mutationFn: ({ id, fromLineNum }: { id: number; fromLineNum: number }) => getRollingLog(id, fromLineNum),
    onSuccess: (chunk) => setLogChunks((current) => [...current, chunk]),
    onError: (error) => message.error(getErrorMessage(error, '加载日志失败'))
  });
  const openEditor = (job?: JobInfo) => {
    setEditingJob(job ?? null);
    form.setFieldsValue({ ...jobDefaults, ...job });
    setNextTriggerTimes([]);
    previewMutation.reset();
    setOpen(true);
  };
  const openEditorByID = async (id: number) => {
    const job = await loadJobMutation.mutateAsync(id);
    setEditingJob(job);
    form.setFieldsValue({ ...jobDefaults, ...job });
    setNextTriggerTimes([]);
    previewMutation.reset();
    setOpen(true);
  };
  const openGlueEditor = async (job: JobInfo) => {
    if (!job.id) {
      return;
    }
    const latestJob = await loadJobMutation.mutateAsync(job.id);
    setGlueJob(latestJob);
    glueForm.setFieldsValue({ glueType: latestJob.glueType ?? 'BEAN', glueSource: '', glueRemark: 'manual save' });
  };
  const openTriggerEditor = (job: JobInfo) => {
    setTriggerJobRecord(job);
    triggerForm.setFieldsValue({
      executorParam: job.executorParam ?? '',
      addressList: ''
    });
  };
  useEffect(() => {
    if (!glue) {
      return;
    }
    glueForm.setFieldsValue({
      glueType: glue.glueType,
      glueSource: glue.glueSource,
      glueRemark: glue.glueRemark || 'manual save'
    });
  }, [glue, glueForm]);
  const latestChunk = logChunks.at(-1);
  const logContent = logChunks
    .map((chunk) => chunk.content)
    .filter(Boolean)
    .join('\n');
  const resolveGroupTitle = (jobGroup?: number) => {
    const group = groups.find((item) => item.id === jobGroup);
    return group?.title || `执行器 #${jobGroup ?? '-'}`;
  };
  const resolveTriggerGroup = (jobGroup?: number) => groups.find((item) => item.id === jobGroup);
  const openLog = (id: number) => {
    eventSourceRef.current?.close();
    eventSourceRef.current = undefined;
    setSelectedLogId(id);
    setSelectedLog(undefined);
    setLogChunks([]);
    rollingLog.reset();
    openLogMutation.mutate(id);
  };
  const openLatestJobLog = async (job: JobInfo) => {
    if (!job.id) {
      return;
    }
    const logs = await listLogs({ jobId: job.id });
    const latestLog = logs[0];
    if (!latestLog) {
      message.warning(t.noRecentLogs);
      return;
    }
    openLog(latestLog.id);
  };
  const handleTriggerSuccess = (result: TriggerJobResult) => {
    const logCount = result.logIds.length;
    const childCount = result.childLogIds.length;
    const parts = [renderTriggerStatus(result.status)];
    if (logCount > 0) {
      parts.push(`主日志 ${logCount} 条`);
    }
    if (childCount > 0) {
      parts.push(`子任务日志 ${childCount} 条`);
    }
    message.success(parts.join('，'));
    if (logCount === 1 && result.logId > 0) {
      openLog(result.logId);
    }
  };
  const loadNextChunk = () => {
    if (selectedLogId === undefined || rollingLog.isPending || openLogMutation.isPending || latestChunk?.end) {
      return;
    }
    rollingLog.mutate({ id: selectedLogId, fromLineNum: (latestChunk?.toLineNum ?? 0) + 1 });
  };
  const closeLog = () => {
    eventSourceRef.current?.close();
    eventSourceRef.current = undefined;
    setSelectedLogId(undefined);
    setSelectedLog(undefined);
    setLogChunks([]);
    setFollowLive(false);
    openLogMutation.reset();
    rollingLog.reset();
  };
  useEffect(() => {
    eventSourceRef.current?.close();
    eventSourceRef.current = undefined;
    if (!followLive || selectedLogId === undefined) {
      return;
    }
    const nextLine = (logChunks.at(-1)?.toLineNum ?? 0) + 1;
    const source = streamRollingLog(selectedLogId, nextLine);
    eventSourceRef.current = source;
    source.addEventListener('chunk', (event) => {
      const payload = JSON.parse((event as MessageEvent).data) as RollingLog;
      setLogChunks((current) => [...current, payload]);
    });
    source.addEventListener('end', () => {
      source.close();
      if (eventSourceRef.current === source) {
        eventSourceRef.current = undefined;
      }
      setFollowLive(false);
    });
    source.addEventListener('error', () => {
      source.close();
      if (eventSourceRef.current === source) {
        eventSourceRef.current = undefined;
      }
      setFollowLive(false);
      message.error(t.runtimeInterrupted);
    });
    return () => {
      source.close();
      if (eventSourceRef.current === source) {
        eventSourceRef.current = undefined;
      }
    };
  }, [followLive, selectedLogId, logChunks]);
  return (
    <>
      <div className="page-title">
        <Typography.Title level={3}>{t.jobsPageTitle}</Typography.Title>
        <Button icon={<PlusOutlined />} type="primary" onClick={() => openEditor()}>{t.createJob}</Button>
      </div>
      <Card>
        <Form
          name="jobSearch"
          form={searchForm}
          layout="inline"
          style={{ marginBottom: 16 }}
          onFinish={(values) => setFilters(values)}
        >
          <Form.Item name="jobGroup" label={t.executor}>
            <Select
              allowClear
              showSearch
              placeholder={t.allExecutors}
              style={{ width: 220 }}
              optionFilterProp="label"
              options={groups.map((group) => ({
                value: group.id,
                label: group.id ? `${group.title} (ID ${group.id})` : group.title
              }))}
            />
          </Form.Item>
          <Form.Item name="triggerStatus" label={t.filterStatus}>
            <Select
              allowClear
              placeholder={t.allOption}
              style={{ width: 120 }}
              options={[{ value: 1, label: t.running }, { value: 0, label: t.stop }]}
            />
          </Form.Item>
          <Form.Item name="jobDesc" label={t.searchJob}>
            <Input allowClear placeholder={t.keyword} />
          </Form.Item>
          <Form.Item name="executorHandler" label={t.searchHandler}>
            <Input allowClear placeholder="JobHandler" />
          </Form.Item>
          <Form.Item name="author" label={t.searchOwner}>
            <Input allowClear placeholder={t.owner} />
          </Form.Item>
          <Form.Item>
            <Space>
              <Button type="primary" htmlType="submit">{t.search}</Button>
              <Button onClick={() => {
                searchForm.resetFields();
                setFilters({});
              }}>{t.reset}</Button>
            </Space>
          </Form.Item>
        </Form>
        <Table rowKey="id" dataSource={data} columns={[
          { title: t.jobId, dataIndex: 'id', width: 88 },
          {
            title: t.jobDescHandler,
            render: (_, record) => (
              <Space direction="vertical" size={4}>
                <Typography.Text>{record.jobDesc}</Typography.Text>
                <Typography.Text type="secondary">
                  {`${record.executorHandler} · ID ${record.id ?? '-'}`}
                </Typography.Text>
              </Space>
            )
          },
          {
            title: t.ownerTime,
            render: (_, record) => (
              <Space direction="vertical" size={4}>
                <Typography.Text>{record.author || t.unconfiguredOwner}</Typography.Text>
                <Typography.Text type="secondary">{`创建：${record.createdAt || '-'}`}</Typography.Text>
                <Typography.Text type="secondary">{`更新：${record.updatedAt || '-'}`}</Typography.Text>
              </Space>
            )
          },
          {
            title: t.executor,
            dataIndex: 'jobGroup',
            width: 180,
            render: (value: number) => (
              <Space direction="vertical" size={0}>
                <Typography.Text>{resolveGroupTitle(value)}</Typography.Text>
                <Typography.Text type="secondary">{`ID ${value}`}</Typography.Text>
              </Space>
            )
          },
          {
            title: t.scheduleConfig,
            render: (_, record) => (
              <Space direction="vertical" size={4}>
                <Typography.Text>{record.scheduleType}</Typography.Text>
                <Typography.Text type="secondary" ellipsis={{ tooltip: record.scheduleConf || t.noConfig }}>
                  {record.scheduleConf || t.noConfig}
                </Typography.Text>
                <Typography.Text type="secondary">
                  {`最近：${formatTriggerEpoch(record.triggerLastTime)} / 下次：${formatTriggerEpoch(record.triggerNextTime)}`}
                </Typography.Text>
              </Space>
            )
          },
          {
            title: t.routeBlock,
            render: (_, record) => (
              <Space direction="vertical" size={4}>
                <Typography.Text>{record.executorRouteStrategy ?? 'FIRST'}</Typography.Text>
                <Typography.Text type="secondary">{record.executorBlockStrategy ?? 'SERIAL_EXECUTION'}</Typography.Text>
              </Space>
            )
          },
          {
            title: t.retryTimeoutStrategy,
            render: (_, record) => (
              <Space direction="vertical" size={4}>
                <Typography.Text>{record.misfireStrategy ?? 'DO_NOTHING'}</Typography.Text>
                <Typography.Text type="secondary">
                  {`重试 ${record.executorFailRetryCount ?? 0} 次 / 超时 ${record.executorTimeout ?? 0} 秒`}
                </Typography.Text>
              </Space>
            )
          },
          {
            title: t.runModeAlertStatus,
            render: (_, record) => (
              <Space direction="vertical" size={4}>
                <Typography.Text>{`${record.glueType ?? 'BEAN'} / ${record.executorHandler || t.unconfiguredHandler}`}</Typography.Text>
                <Typography.Text type="secondary">
                  {record.alarmEmail ? `告警邮箱 ${record.alarmEmail}` : t.unconfiguredAlarmEmail}
                </Typography.Text>
                <Space size={8} wrap>
                  {renderJobStatus(record.triggerStatus)}
                  <Typography.Text type="secondary">{record.triggerStatus === 1 ? t.schedulerEnabled : t.schedulerStopped}</Typography.Text>
                </Space>
              </Space>
            )
          },
          {
            title: t.jobParamChildJob,
            render: (_, record) => (
              <Space direction="vertical" size={4}>
                <Typography.Text ellipsis={{ tooltip: record.executorParam || t.noJobParam }}>
                  {record.executorParam || t.noJobParam}
                </Typography.Text>
                <Typography.Text type="secondary">
                  {record.childJobId ? `子任务: ${record.childJobId}` : t.noChildJob}
                </Typography.Text>
                <Typography.Text type="secondary">
                  {`重试 ${record.executorFailRetryCount ?? 0} 次 / 超时 ${record.executorTimeout ?? 0} 秒`}
                </Typography.Text>
              </Space>
            )
          },
          { title: t.actions, render: (_, record) => (
            <Space wrap>
              <Button type="link" loading={loadJobMutation.isPending && loadJobMutation.variables === record.id} onClick={() => record.id && openEditorByID(record.id)}>{t.edit}</Button>
              {record.triggerStatus === 1 ? (
                <Popconfirm title={t.stop} onConfirm={() => record.id && stopMutation.mutate(record.id, { onSuccess: () => message.success(t.stopped) })}>
                  <Button type="link">{t.stop}</Button>
                </Popconfirm>
              ) : (
                <Popconfirm title={t.start} onConfirm={() => record.id && startMutation.mutate(record.id, { onSuccess: () => message.success(t.started) })}>
                  <Button type="link">{t.start}</Button>
                </Popconfirm>
              )}
              <Button type="link" onClick={() => openTriggerEditor(record)}>{t.trigger}</Button>
              <Button type="link" onClick={() => void openLatestJobLog(record)}>{t.viewLog}</Button>
              <Button type="link" icon={<CodeOutlined />} loading={loadJobMutation.isPending && loadJobMutation.variables === record.id} onClick={() => void openGlueEditor(record)}>GLUE</Button>
              <Popconfirm title={t.delete} description="删除后不可恢复" onConfirm={() => record.id && deleteMutation.mutate(record.id, { onSuccess: () => message.success(t.deleted) })}>
                <Button type="link" danger>{t.delete}</Button>
              </Popconfirm>
            </Space>
          ) }
        ]} />
      </Card>
      <Modal
        title={t.jobEditorTitle}
        open={open}
        width={760}
        confirmLoading={mutation.isPending || loadJobMutation.isPending}
        onCancel={() => {
          setOpen(false);
          setEditingJob(null);
        }}
        onOk={() => form.submit()}
      >
        <Form
          name="jobEditor"
          form={form}
          layout="vertical"
          onFinish={(values) => mutation.mutate({ ...jobDefaults, ...editingJob, ...values } as JobInfo, {
            onSuccess: () => {
              setOpen(false);
              setEditingJob(null);
            }
          })}
          initialValues={jobDefaults}
        >
          <Form.Item name="id" hidden><Input /></Form.Item>
          {editingJob?.id ? (
            <Form.Item label={t.currentJobOverview}>
              <Space direction="vertical" size={8} style={{ width: '100%' }}>
                <Space wrap>
                  {renderJobStatus(editingJob.triggerStatus)}
                  <Tag>{editingJob.glueType ?? 'BEAN'}</Tag>
                  <Tag>{resolveGroupTitle(editingJob.jobGroup)}</Tag>
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">{`执行器: ${resolveGroupTitle(editingJob.jobGroup)}`}</Typography.Text>
                  <Typography.Text type="secondary">{`Handler: ${editingJob.executorHandler || '未配置'}`}</Typography.Text>
                  <Typography.Text type="secondary">{`负责人: ${editingJob.author || '未配置'}`}</Typography.Text>
                  <Typography.Text type="secondary">{`告警邮箱: ${editingJob.alarmEmail || '未配置'}`}</Typography.Text>
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">
                    {`路由 ${editingJob.executorRouteStrategy ?? 'FIRST'} / 阻塞 ${editingJob.executorBlockStrategy ?? 'SERIAL_EXECUTION'}`}
                  </Typography.Text>
                  <Typography.Text type="secondary">
                    {`过期 ${editingJob.misfireStrategy ?? 'DO_NOTHING'} / 重试 ${editingJob.executorFailRetryCount ?? 0} 次 / 超时 ${editingJob.executorTimeout ?? 0} 秒`}
                  </Typography.Text>
                  <Typography.Text type="secondary">{`最近调度：${formatTriggerEpoch(editingJob.triggerLastTime)}`}</Typography.Text>
                  <Typography.Text type="secondary">{`下次调度：${formatTriggerEpoch(editingJob.triggerNextTime)}`}</Typography.Text>
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text ellipsis={{ tooltip: editingJob.executorParam || '无任务参数' }}>
                    {`当前参数: ${editingJob.executorParam || '无任务参数'}`}
                  </Typography.Text>
                  <Typography.Text type="secondary">
                    {editingJob.childJobId ? `当前子任务: ${editingJob.childJobId}` : '当前无子任务'}
                  </Typography.Text>
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">{`创建时间：${editingJob.createdAt || '-'}`}</Typography.Text>
                  <Typography.Text type="secondary">{`更新时间：${editingJob.updatedAt || '-'}`}</Typography.Text>
                </Space>
              </Space>
            </Form.Item>
          ) : null}
          <Form.Item name="jobDesc" label={t.jobDescription} rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="jobGroup" label={t.executor} rules={[{ required: true }]}>
            <Select
              showSearch
              optionFilterProp="label"
              options={groups.map((group) => ({
                value: group.id,
                label: group.id ? `${group.title} (ID ${group.id})` : group.title
              }))}
            />
          </Form.Item>
          <Form.Item name="author" label={t.owner} rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="scheduleType" label={t.scheduleType}><Select options={[{ value: 'CRON' }, { value: 'FIX_RATE' }, { value: 'FIX_DELAY' }]} /></Form.Item>
          <Form.Item name="scheduleConf" label={t.cronIntervalConfig} rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item label={t.triggerTimePreview}>
            <Space direction="vertical" size={8} style={{ width: '100%' }}>
              <Button
                onClick={async () => {
                  const values = await form.validateFields(['scheduleType', 'scheduleConf']);
                  previewMutation.mutate({
                    scheduleType: values.scheduleType,
                    scheduleConf: values.scheduleConf
                  });
                }}
                loading={previewMutation.isPending}
              >
                {t.previewNextFiveTriggers}
              </Button>
              {nextTriggerTimes.length > 0 ? (
                <Space direction="vertical" size={4}>
                  {nextTriggerTimes.map((time) => (
                    <Typography.Text key={time} code>{time}</Typography.Text>
                  ))}
                </Space>
              ) : (
                <Typography.Text type="secondary">{t.previewScheduleHint}</Typography.Text>
              )}
            </Space>
          </Form.Item>
          <Form.Item name="executorHandler" label="JobHandler" rules={[{ required: true }]}><Input /></Form.Item>
          <Collapse items={[{ key: 'advanced', label: t.advancedSettings, children: (
            <>
              <Form.Item name="misfireStrategy" label={t.misfireStrategy}><Select options={[{ value: 'DO_NOTHING' }, { value: 'FIRE_ONCE_NOW' }]} /></Form.Item>
              <Form.Item name="executorRouteStrategy" label={t.routeStrategy}><Select options={[{ value: 'FIRST' }, { value: 'LAST' }, { value: 'ROUND' }, { value: 'RANDOM' }, { value: 'CONSISTENT_HASH' }, { value: 'LEAST_FREQUENTLY_USED' }, { value: 'LEAST_RECENTLY_USED' }, { value: 'FAILOVER' }, { value: 'BUSYOVER' }, { value: 'SHARDING_BROADCAST' }]} /></Form.Item>
              <Form.Item name="executorBlockStrategy" label={t.blockStrategy}><Select options={[{ value: 'SERIAL_EXECUTION' }, { value: 'DISCARD_LATER' }, { value: 'COVER_EARLY' }]} /></Form.Item>
              <Form.Item name="executorTimeout" label={t.timeoutSeconds}><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
              <Form.Item name="executorFailRetryCount" label={t.failRetryCount}><InputNumber min={0} style={{ width: '100%' }} /></Form.Item>
              <Form.Item name="glueType" label={t.runMode}>
                <Select
                  options={[{ value: 'BEAN' }, { value: 'GLUE_GROOVY' }, { value: 'GLUE_SHELL' }, { value: 'GLUE_PYTHON' }, { value: 'GLUE_PYTHON2' }, { value: 'GLUE_PHP' }, { value: 'GLUE_NODEJS' }, { value: 'GLUE_POWERSHELL' }]}
                  onChange={(value) => {
                    if (editingJob?.id) {
                      return;
                    }
                    form.setFieldsValue({
                      glueType: value,
                      glueSource: resolveGlueSource(value),
                      glueRemark: value === 'BEAN' ? '' : 'GLUE代码初始化'
                    });
                  }}
                />
              </Form.Item>
              <Form.Item noStyle shouldUpdate={(prev, next) => prev.glueType !== next.glueType}>
                {({ getFieldValue }) => {
                  const glueType = getFieldValue('glueType');
                  if (!glueType || glueType === 'BEAN') {
                    return null;
                  }
                  return (
                    <>
                      <Form.Item name="glueRemark" label={t.glueInitRemark}>
                        <Input placeholder={t.glueInitRemarkPlaceholder} />
                      </Form.Item>
                      <Form.Item name="glueSource" label={t.glueInitSource}>
                        <Input.TextArea rows={10} placeholder={t.glueInitSourcePlaceholder} />
                      </Form.Item>
                    </>
                  );
                }}
              </Form.Item>
              <Form.Item name="executorParam" label={t.jobParam}><Input.TextArea /></Form.Item>
              <Form.Item name="childJobId" label={t.childJobIdLabel}><Input placeholder={t.multipleIdsComma} /></Form.Item>
              <Form.Item name="alarmEmail" label={t.alarmEmailLabel}><Input /></Form.Item>
            </>
          ) }]} />
        </Form>
      </Modal>
      <Modal
        title={triggerJobRecord ? `${t.manualTrigger} - ${triggerJobRecord.jobDesc}` : t.manualTrigger}
        open={Boolean(triggerJobRecord)}
        onCancel={() => {
          setTriggerJobRecord(null);
          triggerForm.resetFields();
        }}
        onOk={() => triggerForm.submit()}
        confirmLoading={triggerMutation.isPending}
      >
        <Form
          form={triggerForm}
          layout="vertical"
          onFinish={(values) => {
            if (!triggerJobRecord?.id) {
              return;
            }
            triggerMutation.mutate({
              id: triggerJobRecord.id,
              payload: {
                executorParam: values.executorParam?.trim() || undefined,
                addressList: values.addressList?.trim() || undefined
              }
            }, {
              onSuccess: (result) => {
                handleTriggerSuccess(result);
                setTriggerJobRecord(null);
                triggerForm.resetFields();
              }
            });
          }}
        >
          {triggerJobRecord ? (
            <Form.Item label={t.currentTriggerContext}>
              <Space direction="vertical" size={8} style={{ width: '100%' }}>
                <Space wrap>
                  {renderJobStatus(triggerJobRecord.triggerStatus)}
                  <Tag>{t.taskNumber(triggerJobRecord.id)}</Tag>
                  <Tag>{resolveGroupTitle(triggerJobRecord.jobGroup)}</Tag>
                  <Tag>{triggerJobRecord.glueType ?? 'BEAN'}</Tag>
                </Space>
                <Typography.Text>{`执行器: ${resolveGroupTitle(triggerJobRecord.jobGroup)}`}</Typography.Text>
                <Typography.Text>{`Handler: ${triggerJobRecord.executorHandler || t.unconfigured}`}</Typography.Text>
                <Typography.Text type="secondary">
                  {`路由 ${triggerJobRecord.executorRouteStrategy ?? 'FIRST'} / 阻塞 ${triggerJobRecord.executorBlockStrategy ?? 'SERIAL_EXECUTION'} / 失败策略 ${triggerJobRecord.misfireStrategy ?? 'DO_NOTHING'}`}
                </Typography.Text>
                <Typography.Text type="secondary">
                  {`默认任务参数: ${triggerJobRecord.executorParam || t.noJobParam}`}
                </Typography.Text>
                <Typography.Text type="secondary">
                  {(() => {
                    const group = resolveTriggerGroup(triggerJobRecord.jobGroup);
                    const registryAddresses = splitAddresses(group?.registryList);
                    const manualAddresses = splitAddresses(group?.addressList);
                    if (registryAddresses.length > 0) {
                      return `当前优先使用自动注册节点，共 ${registryAddresses.length} 个在线地址。`;
                    }
                    if (manualAddresses.length > 0) {
                      return `当前无注册节点，回退使用手动地址，共 ${manualAddresses.length} 个可选地址。`;
                    }
                    return t.noExecutorAddressFound;
                  })()}
                </Typography.Text>
                <Typography.Text type="secondary">
                  {triggerJobRecord.childJobId ? `成功后会继续触发子任务: ${triggerJobRecord.childJobId}` : t.noConfiguredChildJob}
                </Typography.Text>
              </Space>
            </Form.Item>
          ) : null}
          <Form.Item name="executorParam" label={t.currentTaskParam}>
            <Input.TextArea rows={4} placeholder={t.useDefaultTaskParam} />
          </Form.Item>
          <Form.Item name="addressList" label={t.targetExecutorAddress}>
            <Input.TextArea rows={4} placeholder={t.targetExecutorAddressHint} />
          </Form.Item>
        </Form>
      </Modal>
      <Drawer
        title={t.rollingLogTitle(selectedLogId)}
        open={selectedLogId !== undefined}
        onClose={closeLog}
        width={720}
        extra={
          <Space>
            <Typography.Text type="secondary">
              {latestChunk ? `${latestChunk.fromLineNum}-${latestChunk.toLineNum}` : '1-0'}
            </Typography.Text>
            <Space size={4}>
              <Typography.Text type="secondary">{t.followLive}</Typography.Text>
              <Switch checked={followLive} onChange={setFollowLive} disabled={selectedLogId === undefined || openLogMutation.isPending || isLogFinished(selectedLog)} />
            </Space>
            <Button onClick={loadNextChunk} loading={rollingLog.isPending} disabled={!latestChunk || latestChunk.end || openLogMutation.isPending}>
              {t.loadMore}
            </Button>
          </Space>
        }
      >
        {selectedLog ? (
          <Space direction="vertical" size={8} style={{ width: '100%', marginBottom: 16 }}>
            <Typography.Text>{`执行器: ${resolveGroupTitle(selectedLog.jobGroup)}`}</Typography.Text>
            <Typography.Text>{`Handler: ${selectedLog.executorHandler}`}</Typography.Text>
            <Typography.Text>{`状态: ${selectedLog.triggerCode !== 200 ? '待触发' : selectedLog.handleCode === 200 ? '成功' : selectedLog.handleCode > 0 ? '失败' : '运行中'}`}</Typography.Text>
            <Typography.Text type="secondary">{`执行器 ID: ${selectedLog.jobGroup}`}</Typography.Text>
            <Typography.Text type="secondary">{`触发时间: ${selectedLog.triggerTime || '-'}`}</Typography.Text>
            <Typography.Text type="secondary">{`完成时间: ${selectedLog.handleTime || '-'}`}</Typography.Text>
            <Typography.Text type="secondary">{`${t.address}: ${selectedLog.executorAddress || t.unreturnedExecutorAddress}`}</Typography.Text>
            <LogMessageBlock triggerMsg={selectedLog.triggerMsg} handleMsg={selectedLog.handleMsg} />
          </Space>
        ) : null}
        <pre className="log-viewer">
          {openLogMutation.isPending || (rollingLog.isPending && logChunks.length === 0) ? t.loading : logContent || t.noLogContent}
        </pre>
      </Drawer>
      <Modal
        title={glueJob ? `${t.glueSourceTitle} - ${glueJob.jobDesc}` : t.glueSourceTitle}
        open={Boolean(glueJob)}
        width={860}
        onCancel={() => setGlueJob(null)}
        onOk={() => glueForm.submit()}
        okText={t.saveVersion}
        confirmLoading={glueMutation.isPending}
      >
        <Form
          name="jobGlue"
          form={glueForm}
          layout="vertical"
          onFinish={(values) => glueMutation.mutate(values, { onSuccess: () => message.success(t.glueSaved) })}
        >
          {glueJob?.id ? (
            <Form.Item label={t.currentTaskContext}>
              <Space direction="vertical" size={8} style={{ width: '100%' }}>
                <Space wrap>
                  {renderJobStatus(glueJob.triggerStatus)}
                  <Tag>{`任务 #${glueJob.id}`}</Tag>
                  <Tag>{resolveGroupTitle(glueJob.jobGroup)}</Tag>
                  <Tag>{glueJob.glueType ?? 'BEAN'}</Tag>
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text>{`${t.taskDescription}: ${glueJob.jobDesc || t.unconfigured}`}</Typography.Text>
                  <Typography.Text type="secondary">{`执行器: ${resolveGroupTitle(glueJob.jobGroup)}`}</Typography.Text>
                  <Typography.Text type="secondary">{`Handler: ${glueJob.executorHandler || t.unconfigured}`}</Typography.Text>
                  <Typography.Text type="secondary">{`负责人: ${glueJob.author || t.unconfigured}`}</Typography.Text>
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">{`${t.scheduleLabel}: ${glueJob.scheduleType || '-'} / ${glueJob.scheduleConf || t.unconfigured}`}</Typography.Text>
                  <Typography.Text type="secondary">
                    {`路由 ${glueJob.executorRouteStrategy ?? 'FIRST'} / 阻塞 ${glueJob.executorBlockStrategy ?? 'SERIAL_EXECUTION'}`}
                  </Typography.Text>
                  <Typography.Text type="secondary">
                    {`失败策略 ${glueJob.misfireStrategy ?? 'DO_NOTHING'} / 重试 ${glueJob.executorFailRetryCount ?? 0} 次 / 超时 ${glueJob.executorTimeout ?? 0} 秒`}
                  </Typography.Text>
                  <Typography.Text type="secondary">
                    {glueJob.alarmEmail ? `告警邮箱 ${glueJob.alarmEmail}` : t.unconfiguredAlarmEmail}
                  </Typography.Text>
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text ellipsis={{ tooltip: glueJob.executorParam || t.noJobParam }}>
                    {`当前参数: ${glueJob.executorParam || t.noJobParam}`}
                  </Typography.Text>
                  <Typography.Text type="secondary">
                    {glueJob.childJobId ? `当前子任务: ${glueJob.childJobId}` : t.noChildJob}
                  </Typography.Text>
                  <Typography.Text type="secondary">{`最近调度：${formatTriggerEpoch(glueJob.triggerLastTime)}`}</Typography.Text>
                  <Typography.Text type="secondary">{`下次调度：${formatTriggerEpoch(glueJob.triggerNextTime)}`}</Typography.Text>
                  <Typography.Text type="secondary">{`${t.currentVersionTime}: ${glue?.updateTime || t.unsaved}`}</Typography.Text>
                  <Typography.Text type="secondary">{`${t.firstVersionTime}: ${glue?.addTime || t.unsaved}`}</Typography.Text>
                </Space>
              </Space>
            </Form.Item>
          ) : null}
          <Form.Item name="glueType" label={t.runMode}>
            <Select options={[{ value: 'BEAN' }, { value: 'GLUE_GROOVY' }, { value: 'GLUE_SHELL' }, { value: 'GLUE_PYTHON' }, { value: 'GLUE_PHP' }, { value: 'GLUE_NODEJS' }, { value: 'GLUE_POWERSHELL' }]} />
          </Form.Item>
          <Form.Item name="glueSource" label={t.sourceCode}>
            <Input.TextArea rows={12} placeholder={t.sourceCodePlaceholder} />
          </Form.Item>
          <Form.Item name="glueRemark" label={t.remark} rules={[{ required: true }]}>
            <Input maxLength={128} />
          </Form.Item>
        </Form>
        <Typography.Title level={5}>{t.versionHistory}</Typography.Title>
        <Table
          size="small"
          rowKey="id"
          dataSource={glueHistory}
          pagination={false}
          columns={[
            { title: t.saveTime, dataIndex: 'updateTime' },
            { title: t.runMode, dataIndex: 'glueType' },
            {
              title: t.versionRemark,
              render: (_, record) => (
                <Space direction="vertical" size={4}>
                  <Typography.Text>{`版本 ${record.id ?? '-'}`}</Typography.Text>
                  <Typography.Text type="secondary" ellipsis={{ tooltip: record.glueRemark || t.noRemark }}>
                    {record.glueRemark || t.noRemark}
                  </Typography.Text>
                </Space>
              )
            },
            {
              title: t.sourceTimeSummary,
              render: (_, record) => (
                <Space direction="vertical" size={4}>
                  <Typography.Text ellipsis={{ tooltip: record.glueSource || t.noSourceCode }}>
                    {record.glueSource || t.noSourceCode}
                  </Typography.Text>
                  <Typography.Text type="secondary">
                    {record.addTime ? `创建 ${record.addTime}` : t.missingCreatedTime}
                  </Typography.Text>
                </Space>
              )
            },
            {
              title: t.actions,
              render: (_, record) => (
                <Button
                  type="link"
                  onClick={() => glueForm.setFieldsValue({ glueType: record.glueType, glueSource: record.glueSource, glueRemark: record.glueRemark })}
                >
                  {t.backfill}
                </Button>
              )
            }
          ]}
        />
      </Modal>
    </>
  );
}
