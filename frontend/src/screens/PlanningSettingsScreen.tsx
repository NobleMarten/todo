import { planningSettingsApi } from '../api/planningSettings'
import { PlanningSettingsForm } from '../components/PlanningSettingsForm'
import { ScreenHeader } from '../components/ScreenHeader'

export default function PlanningSettingsScreen() {
  return (
    <div className="screen">
      <ScreenHeader back="/lists" title="Настройки планирования" />
      <PlanningSettingsForm api={planningSettingsApi} />
    </div>
  )
}
