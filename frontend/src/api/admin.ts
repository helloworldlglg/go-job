import { api } from './client';

export interface JobGroup {
  id?: number;
  appName: string;
  title: string;
  addressType?: number;
  addressList?: string;
  registryList?: string;
}

export interface JobInfo {
  id?: number;
  jobGroup: number;
  jobDesc: string;
  author: string;
  alarmEmail?: string;
  scheduleType: string;
  scheduleConf: string;
  executorRouteStrategy: string;
  executorHandler: string;
  executorParam?: string;
}

export interface User {
  id?: number;
  username: string;
  role: number;
  permission: string;
  password?: string;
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

export interface LogReport {
  id: number;
  triggerDay: string;
  runningCount: number;
  sucCount: number;
  failCount: number;
}

export async function login(username: string, password: string) {
  const { data } = await api.post('/api/auth/login', { username, password });
  return data.data;
}

export async function listGroups(): Promise<JobGroup[]> {
  const { data } = await api.get('/api/job-groups');
  return data.data;
}

export async function saveGroup(group: JobGroup) {
  await api.post('/api/job-groups', group);
}

export async function listJobs(): Promise<JobInfo[]> {
  const { data } = await api.get('/api/jobs');
  return data.data;
}

export async function saveJob(job: JobInfo) {
  await api.post('/api/jobs', job);
}

export async function listUsers(): Promise<User[]> {
  const { data } = await api.get('/api/users');
  return data.data;
}

export async function saveUser(user: User) {
  await api.post('/api/users', user);
}

export async function changePassword(password: string) {
  await api.post('/api/profile/password', { password });
}

export async function listLogs(): Promise<JobLog[]> {
  const { data } = await api.get('/api/logs');
  return data.data;
}

export async function listReports(): Promise<LogReport[]> {
  const { data } = await api.get('/api/reports');
  return data.data;
}
