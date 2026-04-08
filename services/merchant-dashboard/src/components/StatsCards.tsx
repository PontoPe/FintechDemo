import type { DashboardStats } from '../api/types'

// formatCents converts integer cents to a dollar string.
// $12000 cents → "$120.00"
// We do this in the frontend (not the backend) because display formatting
// is a presentation concern. The API stays canonical (cents as integers).
function formatCents(cents: number): string {
  return new Intl.NumberFormat('en-US', {
    style: 'currency',
    currency: 'USD',
  }).format(cents / 100)
}

interface StatCardProps {
  label: string
  value: string | number
  color?: string
}

function StatCard({ label, value, color = 'text-gray-900' }: StatCardProps) {
  return (
    <div className="bg-white rounded-xl border border-gray-200 p-5">
      <p className="text-sm text-gray-500">{label}</p>
      <p className={`text-3xl font-semibold mt-1 ${color}`}>{value}</p>
    </div>
  )
}

export default function StatsCards({ stats }: { stats: DashboardStats }) {
  return (
    <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
      <StatCard label="Total Orders" value={stats.total_orders} />
      <StatCard label="Active" value={stats.active_orders} color="text-blue-600" />
      <StatCard label="Completed" value={stats.completed_orders} color="text-green-600" />
      <StatCard
        label="Overdue"
        value={stats.overdue_orders}
        color={stats.overdue_orders > 0 ? 'text-red-600' : 'text-gray-900'}
      />
      <div className="col-span-2 md:col-span-4 bg-white rounded-xl border border-gray-200 p-5">
        <p className="text-sm text-gray-500">Total Sales Volume</p>
        <p className="text-3xl font-semibold mt-1 text-gray-900">
          {formatCents(stats.total_sales_cents)}
        </p>
      </div>
    </div>
  )
}
