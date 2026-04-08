import { useState, useEffect } from 'react'
import { useParams, useNavigate } from 'react-router-dom'
import { useAuth } from '../auth/AuthContext'
import { getTransactionDetail } from '../api/client'
import type { TransactionDetail, Installment } from '../api/types'

function formatCents(cents: number): string {
  return new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD' }).format(cents / 100)
}

function formatDate(iso: string): string {
  return new Date(iso).toLocaleDateString('en-US', {
    month: 'short', day: 'numeric', year: 'numeric',
  })
}

function InstallmentRow({ inst }: { inst: Installment }) {
  const isPaid = inst.status === 'paid'
  const isOverdue = inst.status === 'overdue' ||
    (inst.status === 'pending' && new Date(inst.due_date) < new Date())

  return (
    <div className="flex items-center gap-4 py-3">
      {/* Timeline dot */}
      <div className={`w-8 h-8 rounded-full flex items-center justify-center flex-shrink-0 text-xs font-bold
        ${isPaid ? 'bg-green-100 text-green-700' : isOverdue ? 'bg-red-100 text-red-700' : 'bg-gray-100 text-gray-500'}`}>
        {inst.installment_num}
      </div>

      <div className="flex-1">
        <div className="flex items-center justify-between">
          <span className="text-sm font-medium text-gray-900">{formatCents(inst.amount_cents)}</span>
          <span className={`text-xs font-medium px-2 py-0.5 rounded
            ${isPaid ? 'bg-green-50 text-green-700' : isOverdue ? 'bg-red-50 text-red-700' : 'bg-gray-50 text-gray-500'}`}>
            {isPaid ? 'Paid' : isOverdue ? 'Overdue' : 'Pending'}
          </span>
        </div>
        <div className="text-xs text-gray-400 mt-0.5">
          {isPaid && inst.paid_at
            ? `Paid on ${formatDate(inst.paid_at)}`
            : `Due ${formatDate(inst.due_date)}`}
        </div>
      </div>
    </div>
  )
}

export default function TransactionDetailPage() {
  // useParams extracts the :id URL segment. TypeScript types it as string | undefined
  // because there's no guarantee the route was matched with an id param.
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const { auth } = useAuth()

  const [detail, setDetail] = useState<TransactionDetail | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!auth || !id) return
    getTransactionDetail(auth.token, id)
      .then(setDetail)
      .catch((err) => setError(err.message))
      .finally(() => setLoading(false))
  }, [auth, id])

  const paidCount = detail?.installments.filter((i) => i.status === 'paid').length ?? 0
  const totalCount = detail?.installments.length ?? 0

  return (
    <div className="min-h-screen bg-gray-50">
      <header className="bg-white border-b border-gray-200">
        <div className="max-w-3xl mx-auto px-6 py-4 flex items-center gap-3">
          <button
            onClick={() => navigate(-1)}
            className="text-sm text-gray-500 hover:text-gray-900 transition-colors"
          >
            ← Back
          </button>
          <span className="text-gray-300">/</span>
          <h1 className="text-base font-medium text-gray-900">Transaction Detail</h1>
        </div>
      </header>

      <main className="max-w-3xl mx-auto px-6 py-8">
        {loading && (
          <div className="bg-white rounded-xl border border-gray-200 p-8 text-center text-gray-400 text-sm">
            Loading…
          </div>
        )}

        {error && (
          <div className="bg-red-50 border border-red-200 text-red-700 text-sm rounded-lg px-4 py-3">
            {error}
          </div>
        )}

        {detail && (
          <div className="space-y-4">
            {/* Order summary */}
            <div className="bg-white rounded-xl border border-gray-200 p-6">
              <div className="flex items-start justify-between">
                <div>
                  <h2 className="text-lg font-semibold text-gray-900">{detail.customer_name}</h2>
                  <p className="text-sm text-gray-500">{detail.customer_email}</p>
                </div>
                <span className={`text-xs font-medium px-2.5 py-1 rounded-full
                  ${detail.status === 'completed' ? 'bg-green-50 text-green-700' :
                    detail.status === 'active' ? 'bg-blue-50 text-blue-700' :
                    'bg-red-50 text-red-700'}`}>
                  {detail.status}
                </span>
              </div>

              <div className="mt-6 grid grid-cols-3 gap-4 border-t border-gray-100 pt-4">
                <div>
                  <p className="text-xs text-gray-400">Total</p>
                  <p className="text-lg font-semibold text-gray-900">{formatCents(detail.total_cents)}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-400">Installments paid</p>
                  <p className="text-lg font-semibold text-gray-900">{paidCount} / {totalCount}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-400">Created</p>
                  <p className="text-sm font-medium text-gray-900">{formatDate(detail.created_at)}</p>
                </div>
              </div>

              {/* Progress bar */}
              <div className="mt-4">
                <div className="h-2 bg-gray-100 rounded-full overflow-hidden">
                  <div
                    className="h-full bg-green-500 rounded-full transition-all"
                    style={{ width: totalCount > 0 ? `${(paidCount / totalCount) * 100}%` : '0%' }}
                  />
                </div>
                <p className="text-xs text-gray-400 mt-1">
                  {formatCents(detail.installments.filter(i => i.status === 'paid').reduce((s, i) => s + i.amount_cents, 0))} collected
                  of {formatCents(detail.total_cents)}
                </p>
              </div>
            </div>

            {/* Installment timeline */}
            <div className="bg-white rounded-xl border border-gray-200 px-6">
              <h3 className="text-sm font-medium text-gray-900 py-4 border-b border-gray-100">
                Payment Schedule
              </h3>
              <div className="divide-y divide-gray-100">
                {detail.installments.map((inst) => (
                  <InstallmentRow key={inst.id} inst={inst} />
                ))}
              </div>
            </div>
          </div>
        )}
      </main>
    </div>
  )
}
