import { api } from './client';

export interface JobGroup {
  id?: number;
  appName: string;
  title: string;
  addressType?: number;
  addressList?: string;
  registryList?: string;
  createdAt?: string;
  updatedAt?: string;
}

export interface JobGroupListFilters {
  appName?: string;
  title?: string;
}

export interface JobInfo {
  id?: number;
  jobGroup: number;
  jobDesc: string;
  author: string;
  alarmEmail?: string;
  scheduleType: string;
  scheduleConf: string;
  misfireStrategy?: string;
  executorRouteStrategy: string;
  executorHandler: string;
  executorParam?: string;
  executorBlockStrategy?: string;
  executorTimeout?: number;
  executorFailRetryCount?: number;
  glueType?: string;
  glueSource?: string;
  glueRemark?: string;
  childJobId?: string;
  triggerStatus?: number;
  triggerLastTime?: number;
  triggerNextTime?: number;
  createdAt?: string;
  updatedAt?: string;
}

export interface JobListFilters {
  jobGroup?: number;
  triggerStatus?: number;
  jobDesc?: string;
  executorHandler?: string;
  author?: string;
}

export interface User {
  id?: number;
  username: string;
  role: number;
  permission: string;
  password?: string;
  createdAt?: string;
  updatedAt?: string;
}

export interface UserListFilters {
  username?: string;
  role?: number;
}

export interface CurrentUser {
  username: string;
  role: number;
  permission: string;
  csrfToken: string;
  createdAt?: string;
  updatedAt?: string;
}

export interface JobLog {
  id: number;
  jobId: number;
  jobGroup: number;
  executorAddress: string;
  executorHandler: string;
  triggerCode: number;
  triggerMsg: string;
  handleCode: number;
  handleMsg: string;
  triggerTime?: string;
  handleTime?: string;
}

export interface LogListFilters {
  jobGroup?: number;
  jobId?: number;
  logStatus?: number;
  triggerCode?: number;
  handleCode?: number;
  executorHandler?: string;
  filterTime?: string;
}

export interface RollingLog {
  fromLineNum: number;
  toLineNum: number;
  content: string;
  end: boolean;
}

export interface KillLogResult {
  success: boolean;
  summary?: string;
}

export interface JobStatusResult {
  id: number;
  status: 'started' | 'stopped';
}

export interface ClearLogsResult {
  success: boolean;
  affected?: number;
  summary?: string;
}

export interface EntityMutationResult {
  success: boolean;
  id?: number;
  username?: string;
  appName?: string;
  title?: string;
  summary?: string;
}

export interface SystemConfigItem {
  key: string;
  value: string;
  source?: string;
  createdAt?: string;
  updatedAt?: string;
}

export interface LogReport {
  id: number;
  triggerDay: string;
  runningCount: number;
  sucCount: number;
  failCount: number;
}

export interface LogReportSummary {
  runningCount: number;
  sucCount: number;
  failCount: number;
  totalCount: number;
  reportDayCount: number;
}

export interface LogReportRange {
  latestTriggerDay?: string;
  earliestTriggerDay?: string;
}

export interface ReportsResponse {
  items: LogReport[];
  summary?: LogReportSummary;
  range?: LogReportRange;
  latest?: LogReport;
}

export interface JobGlue {
  id?: number;
  jobId: number;
  glueType: string;
  glueSource: string;
  glueRemark: string;
  addTime?: string;
  updateTime?: string;
}

type LegacyPageEnvelope<T> = {
  data?: T[] | T;
  content?: T[] | T;
  recordsTotal?: number;
  recordsFiltered?: number;
};

type LegacyItemEnvelope<T> = {
  data?: T;
  content?: T;
};

function unwrapListData<T>(payload: { data?: T[] } & LegacyPageEnvelope<T>): T[] {
  if (Array.isArray(payload.data)) {
    return payload.data;
  }
  if (Array.isArray(payload.content)) {
    return payload.content;
  }
  return [];
}

function unwrapItemData<T>(payload: LegacyItemEnvelope<T>): T {
  return payload.data ?? payload.content ?? ({} as T);
}

export async function login(username: string, password: string) {
  const { data } = await api.post('/api/auth/login', { username, password });
  return unwrapItemData<{
    token: string;
    csrfToken: string;
    user: User;
  }>(data);
}

export async function logout() {
  const { data } = await api.post('/api/auth/logout');
  return unwrapItemData<EntityMutationResult>(data);
}

export async function currentUser(): Promise<CurrentUser> {
  const { data } = await api.get('/api/me');
  return unwrapItemData<CurrentUser>(data);
}

export async function listGroups(filters?: JobGroupListFilters): Promise<JobGroup[]> {
  const { data } = await api.get('/api/job-groups', { params: filters });
  return unwrapListData<JobGroup>(data);
}

export async function getGroup(id: number): Promise<JobGroup> {
  const { data } = await api.get(`/api/job-groups/${id}`);
  return unwrapItemData<JobGroup>(data);
}

export async function saveGroup(group: JobGroup) {
  const { data } = await api.post('/api/job-groups', group);
  return unwrapItemData<EntityMutationResult>(data);
}

export async function deleteGroup(id: number) {
  const { data } = await api.delete(`/api/job-groups/${id}`);
  return unwrapItemData<EntityMutationResult>(data);
}

export async function listJobs(filters?: JobListFilters): Promise<JobInfo[]> {
  const { data } = await api.get('/api/jobs', { params: filters });
  return unwrapListData<JobInfo>(data);
}

export async function getJob(id: number): Promise<JobInfo> {
  const { data } = await api.get(`/api/jobs/${id}`);
  return unwrapItemData<JobInfo>(data);
}

export async function saveJob(job: JobInfo) {
  const { data } = await api.post('/api/jobs', job);
  return unwrapItemData<EntityMutationResult>(data);
}

export async function previewNextTriggerTimes(scheduleType: string, scheduleConf: string): Promise<string[]> {
  const { data } = await api.get('/api/jobs/next-trigger-times', { params: { scheduleType, scheduleConf } });
  return data.data ?? data.content ?? [];
}

export async function deleteJob(id: number) {
  const { data } = await api.delete(`/api/jobs/${id}`);
  return unwrapItemData<EntityMutationResult>(data);
}

export async function startJob(id: number): Promise<JobStatusResult> {
  const { data } = await api.post(`/api/jobs/${id}/start`);
  return unwrapItemData<JobStatusResult>(data);
}

export async function stopJob(id: number): Promise<JobStatusResult> {
  const { data } = await api.post(`/api/jobs/${id}/stop`);
  return unwrapItemData<JobStatusResult>(data);
}

export interface TriggerJobPayload {
  executorParam?: string;
  addressList?: string;
}

export interface TriggerJobResult {
  id: number;
  logId: number;
  logIds: number[];
  childLogIds: number[];
  status: string;
  summary?: string;
}

export async function triggerJob(id: number, payload?: TriggerJobPayload): Promise<TriggerJobResult> {
  const { data } = await api.post(`/api/jobs/${id}/trigger`, payload ?? {});
  return unwrapItemData<TriggerJobResult>(data);
}

export async function getJobGlue(id: number): Promise<JobGlue> {
  const { data } = await api.get(`/api/jobs/${id}/glue`);
  return unwrapItemData<JobGlue>(data);
}

export async function listJobGlueHistory(id: number): Promise<JobGlue[]> {
  const { data } = await api.get(`/api/jobs/${id}/glue/history`);
  return unwrapListData<JobGlue>(data);
}

export async function saveJobGlue(id: number, glue: Pick<JobGlue, 'glueType' | 'glueSource' | 'glueRemark'>) {
  const { data } = await api.post(`/api/jobs/${id}/glue`, glue);
  return unwrapItemData<EntityMutationResult>(data);
}

export async function listUsers(filters?: UserListFilters): Promise<User[]> {
  const { data } = await api.get('/api/users', { params: filters });
  return unwrapListData<User>(data);
}

export async function getUser(id: number): Promise<User> {
  const { data } = await api.get(`/api/users/${id}`);
  return unwrapItemData<User>(data);
}

export async function saveUser(user: User) {
  const { data } = await api.post('/api/users', user);
  return unwrapItemData<EntityMutationResult>(data);
}

export async function deleteUser(id: number) {
  const { data } = await api.delete(`/api/users/${id}`);
  return unwrapItemData<EntityMutationResult>(data);
}

export async function changePassword(password: string) {
  const { data } = await api.post('/api/profile/password', { password });
  return unwrapItemData<EntityMutationResult>(data);
}

export async function listLogs(filters?: LogListFilters): Promise<JobLog[]> {
  const { data } = await api.get('/api/logs', { params: filters });
  return unwrapListData<JobLog>(data);
}

export async function getLog(id: number): Promise<JobLog> {
  const { data } = await api.get(`/api/logs/${id}`);
  return unwrapItemData<JobLog>(data);
}

export async function getRollingLog(id: number, fromLineNum = 1): Promise<RollingLog> {
  const { data } = await api.get(`/api/logs/${id}/rolling`, { params: { fromLineNum } });
  if (data.data) {
    return data.data;
  }
  if (data.content && typeof data.content === 'object') {
    return data.content;
  }
  return {
    fromLineNum: data.fromLineNum,
    toLineNum: data.toLineNum,
    content: data.content,
    end: data.end
  };
}

export function streamRollingLog(id: number, fromLineNum = 1) {
  const baseURL = import.meta.env.VITE_API_BASE_URL ?? '';
  const token = typeof window !== 'undefined' ? window.localStorage?.getItem('go_job_token') : null;
  const url = new URL(`${baseURL}/api/logs/${id}/stream`, window.location.origin);
  url.searchParams.set('fromLineNum', String(fromLineNum));
  if (token) {
    url.searchParams.set('token', token);
  }
  return new EventSource(url.toString(), { withCredentials: true });
}

export async function killLog(id: number): Promise<KillLogResult> {
  const { data } = await api.post(`/api/logs/${id}/kill`);
  const payload = data.data ?? {};
  return {
    success: Boolean(data.data),
    summary: typeof payload.summary === 'string' && payload.summary.trim()
      ? payload.summary.trim()
      : (typeof data.msg === 'string' && data.msg.trim() ? data.msg.trim() : undefined)
  };
}

export async function clearLogs(params: { jobGroup: number; jobId: number; type: number }): Promise<ClearLogsResult> {
  const { data } = await api.post('/api/logs/clear', params);
  const payload = data.data ?? {};
  return {
    success: Boolean(data.data),
    affected: typeof payload.affected === 'number' ? payload.affected : (typeof data.content === 'number' ? data.content : undefined),
    summary: typeof payload.summary === 'string' && payload.summary.trim() ? payload.summary.trim() : undefined
  };
}

export async function listReports(): Promise<ReportsResponse> {
  const { data } = await api.get('/api/reports');
  return {
    items: unwrapListData<LogReport>(data),
    summary: data.meta?.summary,
    range: data.meta?.range,
    latest: data.meta?.latest
  };
}

export async function listSystemConfigs(): Promise<SystemConfigItem[]> {
  const { data } = await api.get('/api/system-config');
  return unwrapListData<SystemConfigItem>(data);
}

export async function saveSystemConfig(item: Pick<SystemConfigItem, 'key' | 'value'>) {
  const { data } = await api.post('/api/system-config', item);
  return unwrapItemData<EntityMutationResult>(data);
}
