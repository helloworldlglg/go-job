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
