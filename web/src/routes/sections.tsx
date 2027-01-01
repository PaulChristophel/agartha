import { lazy, Suspense } from 'react';
import { Outlet, Navigate, useRoutes } from 'react-router-dom';

import DashboardLayout from 'src/layouts/dashboard';

import ErrorBoundary from 'src/components/ErrorBoundary.tsx';

import { usePathname } from './hooks';

export const IndexPage = lazy(() => import('src/pages/app'));
export const MinionsPage = lazy(() => import('src/pages/minions'));
export const MinionDetailsPage = lazy(() => import('src/pages/minionDetails'));
export const CompareMinionsPage = lazy(() => import('src/pages/compareMinions'));
export const JobsPage = lazy(() => import('src/pages/jobs'));
export const JobDetailsPage = lazy(() => import('src/pages/jobDetails'));
export const EventsPage = lazy(() => import('src/pages/events'));
export const LiveEventsPage = lazy(() => import('src/pages/liveEvents'));
export const EventDetailsPage = lazy(() => import('src/pages/eventDetails'));
export const LoginPage = lazy(() => import('src/pages/login'));
export const ReturnDetailsPage = lazy(() => import('src/pages/returnDetails'));
export const ConformityDetailsPage = lazy(() => import('src/pages/conformityDetails'));
export const ReturnsPage = lazy(() => import('src/pages/returns'));
export const FunctionsPage = lazy(() => import('src/pages/functions'));
export const ConformityPage = lazy(() => import('src/pages/conformity'));
export const DocsPage = lazy(() => import('src/pages/docs.tsx'));
export const RunPage = lazy(() => import('src/pages/run'));
export const TeamsPage = lazy(() => import('src/pages/teams'));
export const AdminPage = lazy(() => import('src/pages/admin'));
export const InventoriesPage = lazy(() => import('src/pages/inventories'));
export const DevicesPage = lazy(() => import('src/pages/devices'));
export const SavedJobsPage = lazy(() => import('src/pages/savedJobs'));
export const RolloutPage = lazy(() => import('src/pages/rollout'));
export const SchedulesPage = lazy(() => import('src/pages/schedules'));
export const CredentialsPage = lazy(() => import('src/pages/credentials'));
export const StatesPage = lazy(() => import('src/pages/states'));
export const StatesDetailPage = lazy(() => import('src/pages/statesDetail'));
export const PillarPage = lazy(() => import('src/pages/pillar'));
export const PillarDetailPage = lazy(() => import('src/pages/pillarDetail'));
export const PlaybooksPage = lazy(() => import('src/pages/playbooks'));
export const PlaybookPage = lazy(() => import('src/pages/playbook'));
export const AuditLogPage = lazy(() => import('src/pages/auditLog'));
export const PreferencesPage = lazy(() => import('src/pages/preferences'));
export const KeysPage = lazy(() => import('src/pages/keys'));
export const HelpPage = lazy(() => import('src/pages/help'));
export const ChangelogPage = lazy(() => import('src/pages/changelog'));
export const Page404 = lazy(() => import('src/pages/page-not-found'));

// ----------------------------------------------------------------------

export default function Router() {
  const pathname = usePathname();
  const routes = useRoutes([
    {
      element: (
        <DashboardLayout>
          {/* The menu stays, so that people can go on with another page. */}
          <ErrorBoundary resetKey={pathname}>
            <Suspense>
              <Outlet />
            </Suspense>
          </ErrorBoundary>
        </DashboardLayout>
      ),
      children: [
        { element: <IndexPage />, index: true },
        { path: 'conformity', element: <ConformityPage /> },
        { path: 'conformity/:id', element: <ConformityDetailsPage /> },
        { path: 'minions', element: <MinionsPage /> },
        { path: 'minion/:id', element: <MinionDetailsPage /> },
        { path: 'compare-minions', element: <CompareMinionsPage /> },
        { path: 'jobs', element: <JobsPage /> },
        { path: 'job/:jid', element: <JobDetailsPage /> },
        { path: 'events', element: <EventsPage /> },
        { path: 'events/live', element: <LiveEventsPage /> },
        { path: 'event/:id', element: <EventDetailsPage /> },
        { path: 'returns', element: <ReturnsPage /> },
        { path: 'return/:jid/:id', element: <ReturnDetailsPage /> },
        { path: 'functions', element: <FunctionsPage /> },
        { path: 'docs', element: <DocsPage /> },
        { path: 'help', element: <HelpPage /> },
        { path: 'help/:guide', element: <HelpPage /> },
        { path: 'changelog', element: <ChangelogPage /> },
        { path: 'run', element: <RunPage /> },
        { path: 'saved-jobs', element: <SavedJobsPage /> },
        { path: 'inventories', element: <InventoriesPage /> },
        { path: 'devices/:id', element: <DevicesPage /> },
        { path: 'teams', element: <TeamsPage /> },
        { path: 'admin', element: <AdminPage /> },
        { path: 'rollout/:id', element: <RolloutPage /> },
        { path: 'schedules', element: <SchedulesPage /> },
        { path: 'credentials', element: <CredentialsPage /> },
        { path: 'states', element: <StatesPage /> },
        { path: 'states/:id', element: <StatesDetailPage /> },
        { path: 'pillar', element: <PillarPage /> },
        { path: 'pillar/:id', element: <PillarDetailPage /> },
        { path: 'playbooks', element: <PlaybooksPage /> },
        { path: 'playbook/:id', element: <PlaybookPage /> },
        { path: 'audit-log', element: <AuditLogPage /> },
        { path: 'preferences', element: <PreferencesPage /> },
        { path: 'keys', element: <KeysPage /> },
      ],
    },
    {
      path: 'login',
      element: <LoginPage />,
    },
    {
      path: '404',
      element: <Page404 />,
    },
    {
      path: '*',
      element: <Navigate to="/404" replace />,
    },
  ]);

  // For the pages without a menu, and the menu itself.
  return <ErrorBoundary resetKey={pathname}>{routes}</ErrorBoundary>;
}
