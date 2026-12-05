import { WarehouseSimulationPage } from '@/features/simulation/warehouse-page'
import { SimulatedPurchasePage } from '@/features/simulated-purchase/simulated-purchase-page'
import { Navigate, Route, Routes } from 'react-router'
import { AppShell } from '@/components/layout/app-shell'
import { getBusinessModule, navigation } from '@/config/navigation'
import { Dashboard } from '@/features/overview/dashboard'
import { ProductsPage } from '@/features/products/products-page'
import { CustomersPage } from '@/features/customers/customers-page'
import { OrdersPage } from '@/features/orders/orders-page'
import { ReviewsPage } from '@/features/reviews/reviews-page'
import { DataPage } from '@/features/data/data-page'
import { SettingsPage } from '@/features/settings/settings-page'
import { PurchasesPage } from '@/features/purchases/purchases-page'
import { TasksPage } from '@/features/tasks/tasks-page'
import { RadarPage } from '@/features/radar/radar-page'
import { DecisionsPage } from '@/features/decisions/decisions-page'
import { NotFoundPage } from '@/features/workspace/not-found-page'

export function AppRoutes() {
  return (
    <Routes>
      <Route element={<AppShell />}>
        <Route index element={<Navigate to={getBusinessModule('overview').path} replace />} />
        <Route path="/simulation">
          <Route index element={<Navigate to="purchase" replace />} />
          <Route path="purchase" element={<SimulatedPurchasePage />} />
          <Route path="warehouse" element={<WarehouseSimulationPage />} />
        </Route>
        <Route path="/simulated-purchase" element={<Navigate to="/simulation/purchase" replace />} />
        {navigation.filter(module => !module.path.startsWith('/simulation')).map((module) => (
          <Route
            key={module.id}
            path={module.path}
            element={
              module.id === 'overview' || module.id === 'sales' ? (
                <Dashboard key={module.id} salesOnly={module.id === 'sales'} />
              ) : module.id === 'decisions' ? (
                <DecisionsPage />
              ) : module.id === 'radar' ? (
                <RadarPage />
              ) : module.id === 'tasks' ? (
                <TasksPage />
              ) : module.id === 'purchases' ? (
                <PurchasesPage />
              ) : module.id === 'products' ? (
                <ProductsPage />
              ) : module.id === 'customers' ? (
                <CustomersPage />
              ) : module.id === 'orders' ? (
                <OrdersPage />
              ) : module.id === 'reviews' ? (
                <ReviewsPage />
              ) : module.id === 'data' ? (
                <DataPage />
              ) : (
                <SettingsPage />
              )
            }
          />
        ))}
        <Route path="*" element={<NotFoundPage />} />
      </Route>
    </Routes>
  )
}
