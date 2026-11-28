import { BrowserRouter } from 'react-router'
import { AppRoutes } from '@/router/routes'
import { WorkspaceDataProvider } from '@/components/business/workspace-data'

export default function App() {
  return (
    <BrowserRouter>
      <WorkspaceDataProvider>
        <AppRoutes />
      </WorkspaceDataProvider>
    </BrowserRouter>
  )
}
