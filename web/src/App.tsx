import { Header } from '@/components/Header'
import { InboxTab } from '@/components/inbox/InboxTab'
import { SettingsBar } from '@/components/SettingsBar'
import { SteerTab } from '@/components/steer/SteerTab'
import { PrioritiesTab } from '@/components/priorities/PrioritiesTab'
import { TelemetryTab } from '@/components/telemetry/TelemetryTab'
import { TabErrorBoundary } from '@/components/TabErrorBoundary'
import { Tabs, useHashTab } from '@/components/Tabs'
import { UsagePanel } from '@/components/UsagePanel'

export default function App() {
  const [tab, setTab] = useHashTab()
  return (
    <main className="mx-auto max-w-[1280px] space-y-6 p-6">
      <Header />
      <UsagePanel />
      <SettingsBar />
      <Tabs active={tab} onChange={setTab} />
      <TabErrorBoundary key={tab}>
        {tab === 'inbox' ? (
          <InboxTab />
        ) : tab === 'priorities' ? (
          <PrioritiesTab />
        ) : tab === 'steer' ? (
          <SteerTab />
        ) : (
          <TelemetryTab />
        )}
      </TabErrorBoundary>
    </main>
  )
}
