import { BrakeFaults } from '@/components/BrakeFaults'
import { CleanupList } from '@/components/CleanupList'
import { ControllerSection } from '@/components/ControllerSection'
import { Header } from '@/components/Header'
import { QuestionList } from '@/components/QuestionList'
import { ReturnedList } from '@/components/ReturnedList'
import { ScheduledFailures } from '@/components/ScheduledFailures'
import { NightBlock, ParkedBlock, QueueBlock, RunningBlock } from '@/components/RunBlocks'
import { Summary } from '@/components/Summary'
import { PrioritiesTab } from '@/components/priorities/PrioritiesTab'
import { TelemetryTab } from '@/components/telemetry/TelemetryTab'
import { TabErrorBoundary } from '@/components/TabErrorBoundary'
import { Tabs, useHashTab } from '@/components/Tabs'
import { UsagePanel } from '@/components/UsagePanel'

export default function App() {
  const [tab, setTab] = useHashTab()
  return (
    <main className={`mx-auto space-y-6 p-6 ${tab !== 'controller' ? 'max-w-[1180px]' : 'max-w-3xl'}`}>
      <Header />
      <UsagePanel />
      <Tabs active={tab} onChange={setTab} />
      <TabErrorBoundary key={tab}>
        {tab === 'controller' ? (
          <ControllerSection>
            <BrakeFaults />
            <Summary />
            <QuestionList />
            <ReturnedList />
            <RunningBlock />
            <ParkedBlock />
            <QueueBlock />
            <NightBlock />
            <CleanupList />
            <ScheduledFailures />
          </ControllerSection>
        ) : tab === 'priorities' ? (
          <PrioritiesTab />
        ) : (
          <TelemetryTab />
        )}
      </TabErrorBoundary>
    </main>
  )
}
