import { CodeOutlined, PlusOutlined } from '@ant-design/icons';
import { Button, Card, Collapse, Drawer, Form, Input, InputNumber, Modal, Popconfirm, Select, Space, Switch, Table, Tag, Typography, message } from 'antd';
import { useEffect, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { JobGlue, JobInfo, JobListFilters, deleteJob, getJob, getJobGlue, getLog, getRollingLog, listGroups, listJobGlueHistory, listJobs, listLogs, previewNextTriggerTimes, saveJob, saveJobGlue, startJob, stopJob, streamRollingLog, triggerJob, type JobLog, type RollingLog, type TriggerJobResult } from '../api/admin';
import { LogMessageBlock } from '../components/LogMessageBlock';
import { getErrorMessage } from '../lib/api-error';
import { useLocaleText } from '../locales';
import { useAuthStore } from '../stores/auth';
import { PageHeader } from '../components/PageHeader';
import { buildEmptyTableLocale } from '../components/EmptyTableLocale';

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

function renderJobStatus(t: ReturnType<typeof useLocaleText>, value?: number) {
  return value === 1 ? <Tag color="green">{t.running}</Tag> : <Tag>{t.stoppedStatus}</Tag>;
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

function renderTriggerStatus(t: ReturnType<typeof useLocaleText>, status?: string) {
  switch (status) {
    case 'handled':
      return t.handledStatus;
    case 'broadcast_handled':
      return t.broadcastHandledStatus;
    case 'failed':
      return t.failedTriggerStatus;
    case 'no_executor':
      return t.noExecutorStatus;
    case 'triggered':
      return t.createdTriggerStatus;
    default:
      return status || t.unknownStatus;
  }
}

function renderJobOperationStatus(t: ReturnType<typeof useLocaleText>, status?: 'started' | 'stopped') {
  switch (status) {
    case 'started':
      return t.started;
    case 'stopped':
      return t.stopped;
    default:
      return status || t.unknownStatus;
  }
}

function resolveLogStatusText(t: ReturnType<typeof useLocaleText>, triggerCode: number, handleCode: number) {
  if (triggerCode !== 200) {
    return t.pending;
  }
  if (handleCode === 200) {
    return t.success;
  }
  if (handleCode > 0) {
    return t.fail;
  }
  return t.running;
}

export function JobsPage() {
  const t = useLocaleText();
  const role = useAuthStore((state) => state.user?.role);
  const isAdmin = role === 1;
  const [open, setOpen] = useState(false);
  const [triggerJobRecord, setTriggerJobRecord] = useState<JobInfo | null>(null);
  const [glueJob, setGlueJob] = useState<JobInfo | null>(null);
  const [diffTarget, setDiffTarget] = useState<JobGlue | null>(null);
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
  const matchedGroupCount = new Set(data.map((item) => item.jobGroup).filter((value): value is number => typeof value === 'number')).size;
  const runningCount = data.filter((item) => item.triggerStatus === 1).length;
  const stoppedCount = data.filter((item) => item.triggerStatus !== 1).length;
  const glueJobID = glueJob?.id ?? 0;
  const { data: glue } = useQuery({ queryKey: ['jobGlue', glueJobID], queryFn: () => getJobGlue(glueJobID), enabled: glueJobID > 0 });
  const { data: glueHistory = [] } = useQuery({ queryKey: ['jobGlueHistory', glueJobID], queryFn: () => listJobGlueHistory(glueJobID), enabled: glueJobID > 0 });
  const mutation = useMutation({
    mutationFn: saveJob,
    onSuccess: (result) => {
      queryClient.invalidateQueries({ queryKey: ['jobs'] });
      message.success(result.summary || t.saveSuccess);
    },
    onError: (error) => message.error(getErrorMessage(error, t.saveJobFailed))
  });
  const loadJobMutation = useMutation({
    mutationFn: getJob,
    onError: (error) => message.error(getErrorMessage(error, t.loadJobDetailFailed))
  });
  const glueMutation = useMutation({
    mutationFn: (values: Pick<JobGlue, 'glueType' | 'glueSource' | 'glueRemark'>) => saveJobGlue(glueJobID, values),
    onSuccess: (result) => {
      queryClient.invalidateQueries({ queryKey: ['jobs'] });
      queryClient.invalidateQueries({ queryKey: ['jobGlue', glueJobID] });
      queryClient.invalidateQueries({ queryKey: ['jobGlueHistory', glueJobID] });
      message.success(result.summary || t.saveSuccess);
    },
    onError: (error) => message.error(getErrorMessage(error, t.saveGlueFailed))
  });
  const rollbackGlueMutation = useMutation({
    mutationFn: (record: JobGlue) => saveJobGlue(glueJobID, {
      glueType: record.glueType,
      glueSource: record.glueSource,
      glueRemark: `${t.rollbackToVersion(record.id)}`
    }),
    onSuccess: (result, record) => {
      queryClient.invalidateQueries({ queryKey: ['jobs'] });
      queryClient.invalidateQueries({ queryKey: ['jobGlue', glueJobID] });
      queryClient.invalidateQueries({ queryKey: ['jobGlueHistory', glueJobID] });
      glueForm.setFieldsValue({
        glueType: record.glueType,
        glueSource: record.glueSource,
        glueRemark: `${t.rollbackToVersion(record.id)}`
      });
      message.success(result.summary || t.rollbackSuccess);
    },
    onError: (error) => message.error(getErrorMessage(error, t.rollbackGlueFailed))
  });
  const deleteMutation = useMutation({
    mutationFn: deleteJob,
    onSuccess: (result) => {
      queryClient.invalidateQueries({ queryKey: ['jobs'] });
      message.success(result.summary || t.deleteSuccess);
    },
    onError: (error) => message.error(getErrorMessage(error, t.deleteJobFailed))
  });
  const startMutation = useMutation({
    mutationFn: startJob,
    onSuccess: (result) => {
      queryClient.invalidateQueries({ queryKey: ['jobs'] });
      message.success(renderJobOperationStatus(t, result.status));
    },
    onError: (error) => message.error(getErrorMessage(error, t.startJobFailed))
  });
  const stopMutation = useMutation({
    mutationFn: stopJob,
    onSuccess: (result) => {
      queryClient.invalidateQueries({ queryKey: ['jobs'] });
      message.success(renderJobOperationStatus(t, result.status));
    },
    onError: (error) => message.error(getErrorMessage(error, t.stopJobFailed))
  });
  const triggerMutation = useMutation({
    mutationFn: ({ id, payload }: { id: number; payload?: { executorParam?: string; addressList?: string } }) => triggerJob(id, payload),
    onSuccess: (result) => {
      queryClient.invalidateQueries({ queryKey: ['logs'] });
      queryClient.invalidateQueries({ queryKey: ['reports'] });
      handleTriggerSuccess(result);
      setTriggerJobRecord(null);
      triggerForm.resetFields();
    },
    onError: (error) => message.error(getErrorMessage(error, t.triggerJobFailed))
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
      message.error(getErrorMessage(error, t.loadLogDetailFailed));
    }
  });
  const rollingLog = useMutation({
    mutationFn: ({ id, fromLineNum }: { id: number; fromLineNum: number }) => getRollingLog(id, fromLineNum),
    onSuccess: (chunk) => setLogChunks((current) => [...current, chunk]),
    onError: (error) => message.error(getErrorMessage(error, t.loadLogFailed))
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
    return group?.title || t.executorNumber(jobGroup);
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
    const parts = [renderTriggerStatus(t, result.status)];
    if (logCount > 0) {
      parts.push(t.mainLogCount(logCount));
    }
    if (childCount > 0) {
      parts.push(t.childLogCount(childCount));
    }
    if (result.summary?.trim()) {
      parts.push(result.summary.trim());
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
      <PageHeader
        title={t.jobsPageTitle}
        breadcrumbs={[{ key: 'home', title: t.breadcrumbHome }, { key: 'jobs', title: t.jobsPageTitle }]}
        extra={isAdmin ? <Button icon={<PlusOutlined />} type="primary" onClick={() => openEditor()}>{t.createJob}</Button> : null}
      />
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
        <Space direction="vertical" size={4} style={{ marginBottom: 16 }}>
          <Typography.Text type="secondary">
            {data.length > 0 ? t.matchedJobsCoverage(data.length, matchedGroupCount) : t.totalJobs(0)}
          </Typography.Text>
          <Typography.Text type="secondary">
            {t.runningStoppedSummary(runningCount, stoppedCount)}
          </Typography.Text>
        </Space>
        <Table rowKey="id" dataSource={data} pagination={{ pageSize: 10, showSizeChanger: true }} locale={buildEmptyTableLocale(t.noJobsData)} columns={[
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
                <Typography.Text type="secondary">{t.createdAtText(record.createdAt)}</Typography.Text>
                <Typography.Text type="secondary">{t.updatedAtText(record.updatedAt)}</Typography.Text>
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
                  {t.recentNextScheduleText(formatTriggerEpoch(record.triggerLastTime), formatTriggerEpoch(record.triggerNextTime))}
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
                  {t.retryTimeoutText(record.executorFailRetryCount ?? 0, record.executorTimeout ?? 0)}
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
                  {record.alarmEmail ? `${t.alarmEmailLabel} ${record.alarmEmail}` : t.unconfiguredAlarmEmail}
                </Typography.Text>
                <Space size={8} wrap>
                  {renderJobStatus(t, record.triggerStatus)}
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
                  {record.childJobId ? t.childJobText(record.childJobId) : t.noChildJob}
                </Typography.Text>
                <Typography.Text type="secondary">
                  {record.author ? `${t.owner}: ${record.author}` : t.unconfiguredOwner}
                </Typography.Text>
              </Space>
            )
          },
          { title: t.actions, render: (_, record) => (
            <Space wrap>
              <Button type="link" onClick={() => void openLatestJobLog(record)}>{t.viewLog}</Button>
              {isAdmin ? (
                <>
                  <Button type="link" loading={loadJobMutation.isPending && loadJobMutation.variables === record.id} onClick={() => record.id && openEditorByID(record.id)}>{t.edit}</Button>
                  {record.triggerStatus === 1 ? (
                    <Popconfirm
                      title={t.stop}
                      onConfirm={() =>
                        record.id &&
                        stopMutation.mutate(record.id)
                      }
                    >
                      <Button type="link">{t.stop}</Button>
                    </Popconfirm>
                  ) : (
                    <Popconfirm
                      title={t.start}
                      onConfirm={() =>
                        record.id &&
                        startMutation.mutate(record.id)
                      }
                    >
                      <Button type="link">{t.start}</Button>
                    </Popconfirm>
                  )}
                  <Button type="link" onClick={() => openTriggerEditor(record)}>{t.trigger}</Button>
                  <Button type="link" icon={<CodeOutlined />} loading={loadJobMutation.isPending && loadJobMutation.variables === record.id} onClick={() => void openGlueEditor(record)}>GLUE</Button>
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
                  {renderJobStatus(t, editingJob.triggerStatus)}
                  <Tag>{t.taskNumber(editingJob.id)}</Tag>
                  <Tag>{editingJob.glueType ?? 'BEAN'}</Tag>
                  <Tag>{resolveGroupTitle(editingJob.jobGroup)}</Tag>
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">{t.executorNameText(resolveGroupTitle(editingJob.jobGroup))}</Typography.Text>
                  <Typography.Text type="secondary">{t.handlerText(editingJob.executorHandler || t.unconfigured)}</Typography.Text>
                  <Typography.Text type="secondary">{`${t.owner}: ${editingJob.author || t.unconfigured}`}</Typography.Text>
                  <Typography.Text type="secondary">{`${t.alarmEmailLabel}: ${editingJob.alarmEmail || t.unconfigured}`}</Typography.Text>
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">
                    {t.routeBlockText(editingJob.executorRouteStrategy ?? 'FIRST', editingJob.executorBlockStrategy ?? 'SERIAL_EXECUTION')}
                  </Typography.Text>
                  <Typography.Text type="secondary">
                    {t.expiredRetryTimeoutText(editingJob.misfireStrategy ?? 'DO_NOTHING', editingJob.executorFailRetryCount ?? 0, editingJob.executorTimeout ?? 0)}
                  </Typography.Text>
                  <Typography.Text type="secondary">{`${t.startTime}: ${formatTriggerEpoch(editingJob.triggerLastTime)}`}</Typography.Text>
                  <Typography.Text type="secondary">{`${t.endTime}: ${formatTriggerEpoch(editingJob.triggerNextTime)}`}</Typography.Text>
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text ellipsis={{ tooltip: editingJob.executorParam || t.noJobParam }}>
                    {t.currentParamText(editingJob.executorParam || t.noJobParam)}
                  </Typography.Text>
                  <Typography.Text type="secondary">
                    {editingJob.childJobId ? t.currentChildJobText(editingJob.childJobId) : t.noChildJob}
                  </Typography.Text>
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">{t.createdTimeText(editingJob.createdAt)}</Typography.Text>
                  <Typography.Text type="secondary">{t.updatedTimeText(editingJob.updatedAt)}</Typography.Text>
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
      ) : null}
      {isAdmin ? (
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
              });
            }}
          >
          {triggerJobRecord ? (
            <Form.Item label={t.currentTriggerContext}>
              <Space direction="vertical" size={8} style={{ width: '100%' }}>
                <Space wrap>
                  {renderJobStatus(t, triggerJobRecord.triggerStatus)}
                  <Tag>{t.taskNumber(triggerJobRecord.id)}</Tag>
                  <Tag>{resolveGroupTitle(triggerJobRecord.jobGroup)}</Tag>
                  <Tag>{triggerJobRecord.glueType ?? 'BEAN'}</Tag>
                </Space>
                <Typography.Text>{t.executorNameText(resolveGroupTitle(triggerJobRecord.jobGroup))}</Typography.Text>
                <Typography.Text>{t.handlerText(triggerJobRecord.executorHandler || t.unconfigured)}</Typography.Text>
                <Typography.Text type="secondary">
                  {t.routeBlockMisfireText(triggerJobRecord.executorRouteStrategy ?? 'FIRST', triggerJobRecord.executorBlockStrategy ?? 'SERIAL_EXECUTION', triggerJobRecord.misfireStrategy ?? 'DO_NOTHING')}
                </Typography.Text>
                <Typography.Text type="secondary">
                  {t.retryTimeoutText(triggerJobRecord.executorFailRetryCount ?? 0, triggerJobRecord.executorTimeout ?? 0)}
                </Typography.Text>
                <Typography.Text type="secondary">
                  {t.defaultTaskParamText(triggerJobRecord.executorParam || t.noJobParam)}
                </Typography.Text>
                <Typography.Text type="secondary">
                  {(() => {
                    const group = resolveTriggerGroup(triggerJobRecord.jobGroup);
                    const registryAddresses = splitAddresses(group?.registryList);
                    const manualAddresses = splitAddresses(group?.addressList);
                    if (registryAddresses.length > 0) {
                      return t.preferredRegistryAddressCount(registryAddresses.length);
                    }
                    if (manualAddresses.length > 0) {
                      return t.fallbackManualAddressCount(manualAddresses.length);
                    }
                    return t.noExecutorAddressFound;
                  })()}
                </Typography.Text>
                <Typography.Text type="secondary">
                  {triggerJobRecord.childJobId ? t.triggerChildJobText(triggerJobRecord.childJobId) : t.noConfiguredChildJob}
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
      ) : null}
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
            <Typography.Text>{t.executorNameText(resolveGroupTitle(selectedLog.jobGroup))}</Typography.Text>
            <Typography.Text>{t.handlerText(selectedLog.executorHandler)}</Typography.Text>
            <Typography.Text>{t.statusText(resolveLogStatusText(t, selectedLog.triggerCode, selectedLog.handleCode))}</Typography.Text>
            <Typography.Text type="secondary">{t.executorIdText(selectedLog.jobGroup)}</Typography.Text>
            <Typography.Text type="secondary">{t.triggerTimeText(selectedLog.triggerTime)}</Typography.Text>
            <Typography.Text type="secondary">{t.finishTimeText(selectedLog.handleTime)}</Typography.Text>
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
          onFinish={(values) => glueMutation.mutate(values)}
        >
          {glueJob?.id ? (
            <Form.Item label={t.currentTaskContext}>
              <Space direction="vertical" size={8} style={{ width: '100%' }}>
                <Space wrap>
                  {renderJobStatus(t, glueJob.triggerStatus)}
                  <Tag>{t.taskNumber(glueJob.id)}</Tag>
                  <Tag>{resolveGroupTitle(glueJob.jobGroup)}</Tag>
                  <Tag>{glueJob.glueType ?? 'BEAN'}</Tag>
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text>{`${t.taskDescription}: ${glueJob.jobDesc || t.unconfigured}`}</Typography.Text>
                  <Typography.Text type="secondary">{t.executorNameText(resolveGroupTitle(glueJob.jobGroup))}</Typography.Text>
                  <Typography.Text type="secondary">{t.handlerText(glueJob.executorHandler || t.unconfigured)}</Typography.Text>
                  <Typography.Text type="secondary">{`${t.owner}: ${glueJob.author || t.unconfigured}`}</Typography.Text>
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text type="secondary">{`${t.scheduleLabel}: ${glueJob.scheduleType || '-'} / ${glueJob.scheduleConf || t.unconfigured}`}</Typography.Text>
                  <Typography.Text type="secondary">
                    {t.routeBlockText(glueJob.executorRouteStrategy ?? 'FIRST', glueJob.executorBlockStrategy ?? 'SERIAL_EXECUTION')}
                  </Typography.Text>
                  <Typography.Text type="secondary">
                    {t.misfireRetryTimeoutText(glueJob.misfireStrategy ?? 'DO_NOTHING', glueJob.executorFailRetryCount ?? 0, glueJob.executorTimeout ?? 0)}
                  </Typography.Text>
                  <Typography.Text type="secondary">
                    {glueJob.alarmEmail ? `${t.alarmEmailLabel} ${glueJob.alarmEmail}` : t.unconfiguredAlarmEmail}
                  </Typography.Text>
                </Space>
                <Space direction="vertical" size={4}>
                  <Typography.Text ellipsis={{ tooltip: glueJob.executorParam || t.noJobParam }}>
                    {t.currentParamText(glueJob.executorParam || t.noJobParam)}
                  </Typography.Text>
                  <Typography.Text type="secondary">
                    {glueJob.childJobId ? t.currentChildJobText(glueJob.childJobId) : t.noChildJob}
                  </Typography.Text>
                  <Typography.Text type="secondary">{`${t.startTime}: ${formatTriggerEpoch(glueJob.triggerLastTime)}`}</Typography.Text>
                  <Typography.Text type="secondary">{`${t.endTime}: ${formatTriggerEpoch(glueJob.triggerNextTime)}`}</Typography.Text>
                  <Typography.Text type="secondary">{`${t.currentVersionTime}: ${glue?.updateTime || t.unsaved}`}</Typography.Text>
                  <Typography.Text type="secondary">{`${t.firstVersionTime}: ${glue?.addTime || t.unsaved}`}</Typography.Text>
                </Space>
              </Space>
            </Form.Item>
          ) : null}
          <Form.Item name="glueType" label={t.runMode}>
            <Select options={[{ value: 'BEAN' }, { value: 'GLUE_GROOVY' }, { value: 'GLUE_SHELL' }, { value: 'GLUE_PYTHON' }, { value: 'GLUE_PYTHON2' }, { value: 'GLUE_PHP' }, { value: 'GLUE_NODEJS' }, { value: 'GLUE_POWERSHELL' }]} />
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
                  <Typography.Text>{t.versionNumber(record.id)}</Typography.Text>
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
                    {record.addTime ? t.createdAtSummary(record.addTime) : t.missingCreatedTime}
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
            },
            {
              title: t.compareRollback,
              render: (_, record) => (
                <Space>
                  <Button type="link" onClick={() => setDiffTarget(record)}>
                    {t.viewDiff}
                  </Button>
                  <Popconfirm
                    title={t.rollbackConfirmTitle}
                    description={t.rollbackConfirmDescription(record.id)}
                    onConfirm={() => rollbackGlueMutation.mutate(record)}
                    okText={t.rollbackNow}
                    cancelText={t.cancel}
                  >
                    <Button type="link" danger loading={rollbackGlueMutation.isPending && rollbackGlueMutation.variables?.id === record.id}>
                      {t.rollback}
                    </Button>
                  </Popconfirm>
                </Space>
              )
            }
          ]}
        />
      </Modal>
      <Modal
        title={diffTarget ? t.diffVersionTitle(diffTarget.id) : t.viewDiff}
        open={Boolean(diffTarget)}
        footer={null}
        onCancel={() => setDiffTarget(null)}
        width={960}
      >
        {diffTarget ? (
          <Space direction="vertical" size={12} style={{ width: '100%' }}>
            <Typography.Text type="secondary">{t.diffHint}</Typography.Text>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 16 }}>
              <Card size="small" title={t.currentEditorVersion}>
                <Space direction="vertical" size={8} style={{ width: '100%' }}>
                  <Typography.Text>{`${t.runMode}: ${glueForm.getFieldValue('glueType') || '-'}`}</Typography.Text>
                  <Typography.Text>{`${t.remark}: ${glueForm.getFieldValue('glueRemark') || t.noRemark}`}</Typography.Text>
                  <pre className="log-viewer">{glueForm.getFieldValue('glueSource') || t.noSourceCode}</pre>
                </Space>
              </Card>
              <Card size="small" title={t.historyVersion(diffTarget.id)}>
                <Space direction="vertical" size={8} style={{ width: '100%' }}>
                  <Typography.Text>{`${t.runMode}: ${diffTarget.glueType || '-'}`}</Typography.Text>
                  <Typography.Text>{`${t.remark}: ${diffTarget.glueRemark || t.noRemark}`}</Typography.Text>
                  <pre className="log-viewer">{diffTarget.glueSource || t.noSourceCode}</pre>
                </Space>
              </Card>
            </div>
          </Space>
        ) : null}
      </Modal>
    </>
  );
}
