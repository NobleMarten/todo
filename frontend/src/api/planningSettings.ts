import { request } from './client'

export type PlanningSettings = {
  revision: string
  zone: string
  windows: { weekday: number; start: string; end: string }[]
  default_minutes: number
  max_task_minutes: number
  break_minutes: number
  reserve_minutes: number
}

export type PlanningSettingsPatch = Pick<PlanningSettings, 'revision'> & Partial<Omit<PlanningSettings, 'revision'>>

export interface PlanningSettingsApi {
  settings(): Promise<PlanningSettings>
  saveSettings(patch: PlanningSettingsPatch): Promise<PlanningSettings>
}

export const planningSettingsApi: PlanningSettingsApi = {
  settings: () => request<PlanningSettings>('GET', '/day/settings'),
  saveSettings: (patch) => request<PlanningSettings>('PATCH', '/day/settings', { body: patch }),
}
