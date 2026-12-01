import { apiRequest } from '../request';

export interface SkillSummary {
  name: string;
  description: string;
}

export interface Skill extends SkillSummary {
  content: string;
}

export const listSkills = (signal?: AbortSignal) => apiRequest<{ items: SkillSummary[] }>('/skills', { signal });
export const getSkill = (name: string, signal?: AbortSignal) =>
  apiRequest<Skill>(`/skills/${encodeURIComponent(name)}`, { signal });
