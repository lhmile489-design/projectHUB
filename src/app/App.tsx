import { Route, Routes } from "react-router";

import { ChangePasswordRoute, LoginRoute, RequireAuth, SetupRoute } from "@/auth/AuthGate";
import { TooltipProvider } from "@/components/ui/tooltip";
import { AppShell } from "./AppShell";
import { GroupsPage } from "./pages/GroupsPage";
import { MembersPage } from "./pages/MembersPage";
import { MyTasksPage } from "./pages/MyTasksPage";
import { OverviewPage } from "./pages/OverviewPage";
import { ProfilePage } from "./pages/ProfilePage";
import { ProjectsPage } from "./pages/ProjectsPage";
import { SettingsLayout } from "./pages/SettingsLayout";
import { BackupsPage } from "./pages/BackupsPage";
import { TrashPage } from "./pages/TrashPage";

export function App() {
  return (
    <TooltipProvider>
      <Routes>
        <Route path="setup" element={<SetupRoute />} />
        <Route path="login" element={<LoginRoute />} />
        <Route path="change-password" element={<ChangePasswordRoute />} />
        <Route element={<RequireAuth />}>
          <Route element={<AppShell />}>
            <Route index element={<OverviewPage />} />
            <Route path="projects" element={<ProjectsPage />} />
            <Route path="my-tasks" element={<MyTasksPage />} />
            <Route path="trash" element={<TrashPage />} />
            <Route path="settings" element={<SettingsLayout />}>
              <Route index element={<ProfilePage />} />
              <Route path="members" element={<MembersPage />} />
              <Route path="groups" element={<GroupsPage />} />
              <Route path="backups" element={<BackupsPage />} />
            </Route>
          </Route>
        </Route>
      </Routes>
    </TooltipProvider>
  );
}
