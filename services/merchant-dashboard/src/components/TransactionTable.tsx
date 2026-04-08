import { useNavigate } from 'react-router-dom'
import type { Transaction } from '../api/types'

function formatCents(cents: number): string {
  return new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD' }).format(cents / 100)
}

function formatDate(iso: string): string {
  return new Date(iso).toLocaleDateString('en-US', {
    month: 'short', day: 'numeric', year: 'numeric',
  })
}

// Status badges: color-coded so merchants can scan the table at a glance.
// Tailwind's JIT (Just-in-Time) compiler scans your source files for class names
// and only includes the CSS for classes it finds. Don't construct class names
// dynamically (e.g. `text-${color}-600`) — JIT won't detect them. Use full strings.
function StatusBadge({ status }: { status: Transaction['status'] }) {
  const styles: Record<Transaction['status'], string> = {
    active:    'bg-blue-50 text-blue-700 ring-1 ring-blue-200',
    completed: 'bg-green-50 text-green-700 ring-1 ring-green-200',
    defaulted: 'bg-red-50 text-red-700 ring-1 ring-red-200',
    cancelled: 'bg-gray-50 text-gray-600 ring-1 ring-gray-200',
  }
  return (
    <span className={`inline-flex items-center px-2 py-0.5 rounded text-xs font-medium ${styles[status]}`}>
      {status}
    </span>
  )
}

interface TransactionTableProps {
  transactions: Transaction[]
  loading: boolean
}

export default function TransactionTable({ transactions, loading }: TransactionTableProps) {
  const navigate = useNavigate()

  if (loading) {
    return (
      <div className="bg-white rounded-xl border border-gray-200 p-12 text-center text-gray-400 text-sm">
        Loading…
      </div>
    )
  }

  if (transactions.length === 0) {
    return (
      <div className="bg-white rounded-xl border border-gray-200 p-12 text-center text-gray-400 text-sm">
        No transactions found.
      </div>
    )
  }

  return (
    <div className="bg-white rounded-xl border border-gray-200 overflow-hidden">
      <table className="w-full text-sm">
        <thead>
          <tr className="border-b border-gray-100 bg-gray-50">
            <th className="text-left px-4 py-3 text-xs font-medium text-gray-500 uppercase tracking-wide">Customer</th>
            <th className="text-left px-4 py-3 text-xs font-medium text-gray-500 uppercase tracking-wide">Amount</th>
            <th className="text-left px-4 py-3 text-xs font-medium text-gray-500 uppercase tracking-wide">Installments</th>
            <th className="text-left px-4 py-3 text-xs font-medium text-gray-500 uppercase tracking-wide">Status</th>
            <th className="text-left px-4 py-3 text-xs font-medium text-gray-500 uppercase tracking-wide">Date</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-gray-100">
          {transactions.map((tx) => (
            <tr
              key={tx.id}
              onClick={() => navigate(`/dashboard/transactions/${tx.id}`)}
              className="hover:bg-gray-50 cursor-pointer transition-colors"
            >
              <td className="px-4 py-3">
                <div className="font-medium text-gray-900">{tx.customer_name}</div>
                <div className="text-gray-400 text-xs">{tx.customer_email}</div>
              </td>
              <td className="px-4 py-3 text-gray-900 font-medium">{formatCents(tx.total_cents)}</td>
              <td className="px-4 py-3 text-gray-500">{tx.num_installments}x</td>
              <td className="px-4 py-3"><StatusBadge status={tx.status} /></td>
              <td className="px-4 py-3 text-gray-500">{formatDate(tx.created_at)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
