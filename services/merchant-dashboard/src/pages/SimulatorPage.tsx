import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  createOrder, payInstallment,
  MERCHANTS, CUSTOMERS,
  type OrderWithInstallments, type BnplInstallment,
} from '../api/bnpl-client'

// ── Helpers ────────────────────────────────────────────────────────────────

function formatCents(cents: number) {
  return new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD' }).format(cents / 100)
}

function formatDate(iso: string) {
  return new Date(iso).toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' })
}

// ── InstallmentRow ─────────────────────────────────────────────────────────

interface InstallmentRowProps {
  inst: BnplInstallment
  onPay: (id: string, amountCents: number) => void
  onPayWrong: (id: string) => void
  paying: boolean
  result: string | null   // success or error message from last pay attempt
  isError: boolean
}

function InstallmentRow({ inst, onPay, onPayWrong, paying, result, isError }: InstallmentRowProps) {
  const isPaid    = inst.status === 'paid'
  const isPending = inst.status === 'pending'

  return (
    <div className={`flex items-start gap-3 py-3 border-b border-gray-100 last:border-0 ${isPaid ? 'opacity-60' : ''}`}>
      {/* Step indicator */}
      <div className={`mt-0.5 w-7 h-7 rounded-full flex items-center justify-center text-xs font-bold shrink-0
        ${isPaid ? 'bg-green-100 text-green-700' : 'bg-gray-100 text-gray-500'}`}>
        {isPaid ? '✓' : inst.installment_num}
      </div>

      <div className="flex-1 min-w-0">
        <div className="flex items-center justify-between gap-2">
          <div>
            <span className="text-sm font-medium text-gray-900">{formatCents(inst.amount_cents)}</span>
            <span className="text-xs text-gray-400 ml-2">
              {isPaid && inst.paid_at ? `Paid ${formatDate(inst.paid_at)}` : `Due ${formatDate(inst.due_date)}`}
            </span>
          </div>

          {/* Action buttons — only show on pending installments */}
          {isPending && (
            <div className="flex gap-2 shrink-0">
              {/* Pay correct amount — the happy path */}
              <button
                onClick={() => onPay(inst.id, inst.amount_cents)}
                disabled={paying}
                className="text-xs bg-green-600 text-white px-3 py-1 rounded-md hover:bg-green-700 disabled:opacity-40 transition-colors"
              >
                {paying ? '…' : `Pay ${formatCents(inst.amount_cents)}`}
              </button>

              {/* Pay wrong amount — triggers a 422 Unprocessable Entity.
                  Sends $1 regardless of the actual amount. */}
              <button
                onClick={() => onPayWrong(inst.id)}
                disabled={paying}
                title="Send the wrong amount to trigger validation error"
                className="text-xs bg-amber-500 text-white px-2 py-1 rounded-md hover:bg-amber-600 disabled:opacity-40 transition-colors"
              >
                Wrong $
              </button>
            </div>
          )}

          {/* Pay again — only show on paid installments, triggers a 409 Conflict */}
          {isPaid && (
            <button
              onClick={() => onPay(inst.id, inst.amount_cents)}
              disabled={paying}
              title="Try to pay again to trigger double-payment rejection"
              className="text-xs bg-red-100 text-red-700 border border-red-200 px-2 py-1 rounded-md hover:bg-red-200 disabled:opacity-40 transition-colors shrink-0"
            >
              Pay again
            </button>
          )}
        </div>

        {/* Inline result — shows success or the exact API error */}
        {result && (
          <p className={`text-xs mt-1.5 px-2 py-1 rounded ${
            isError ? 'bg-red-50 text-red-700 border border-red-200' : 'bg-green-50 text-green-700 border border-green-200'
          }`}>
            {isError ? '✗' : '✓'} {result}
          </p>
        )}
      </div>
    </div>
  )
}

// ── OrderCard ─────────────────────────────────────────────────────────────

// Per-installment state: what happened after the last pay attempt.
interface InstallmentState {
  paying: boolean
  result: string | null
  isError: boolean
}

interface OrderCardProps {
  item: OrderWithInstallments
  onUpdate: (updated: OrderWithInstallments) => void
}

function OrderCard({ item, onUpdate }: OrderCardProps) {
  // Each installment gets its own loading/result state so they're independent.
  const [instState, setInstState] = useState<Record<string, InstallmentState>>({})

  const paidCount = item.installments.filter(i => i.status === 'paid').length
  const total     = item.installments.length
  const progress  = total > 0 ? (paidCount / total) * 100 : 0

  const merchant = MERCHANTS.find(m => m.id === item.order.merchant_id)
  const customer = CUSTOMERS.find(c => c.id === item.order.customer_id)

  async function handlePay(instId: string, amountCents: number) {
    setInstState(s => ({ ...s, [instId]: { paying: true, result: null, isError: false } }))
    try {
      const result = await payInstallment(instId, amountCents)
      // Replace the installment in local state with the returned (updated) one,
      // and update the order status in case it just completed.
      const updatedInstallments = item.installments.map(i =>
        i.id === instId ? result.installment : i
      )
      onUpdate({ order: result.order, installments: updatedInstallments })
      setInstState(s => ({
        ...s,
        [instId]: { paying: false, result: 'Payment accepted', isError: false },
      }))
    } catch (err) {
      const e = err as Error & { status?: number }
      // Map HTTP status codes to human-readable explanations.
      // This is the educational part: you can see exactly which guard triggered.
      let message = e.message
      if (e.status === 409) message = `409 Conflict — already paid (SELECT FOR UPDATE prevented double charge)`
      if (e.status === 422) message = `422 Unprocessable — wrong amount sent (financial validation rejected it)`
      setInstState(s => ({ ...s, [instId]: { paying: false, result: message, isError: true } }))
    }
  }

  const statusColors: Record<string, string> = {
    active:    'bg-blue-50 text-blue-700 ring-1 ring-blue-200',
    completed: 'bg-green-50 text-green-700 ring-1 ring-green-200',
    defaulted: 'bg-red-50 text-red-700 ring-1 ring-red-200',
    cancelled: 'bg-gray-50 text-gray-600 ring-1 ring-gray-200',
  }

  return (
    <div className="bg-white rounded-xl border border-gray-200 overflow-hidden">
      {/* Order header */}
      <div className="px-5 py-4 border-b border-gray-100">
        <div className="flex items-start justify-between gap-2">
          <div>
            <p className="font-medium text-gray-900">{customer?.name ?? 'Unknown'}</p>
            <p className="text-xs text-gray-400 mt-0.5">{merchant?.name} · {formatCents(item.order.total_cents)}</p>
          </div>
          <span className={`text-xs font-medium px-2 py-0.5 rounded shrink-0 ${statusColors[item.order.status]}`}>
            {item.order.status}
          </span>
        </div>

        {/* Progress bar */}
        <div className="mt-3">
          <div className="flex justify-between text-xs text-gray-400 mb-1">
            <span>{paidCount}/{total} installments paid</span>
            <span>{formatCents(item.installments.filter(i => i.status === 'paid').reduce((s, i) => s + i.amount_cents, 0))} collected</span>
          </div>
          <div className="h-1.5 bg-gray-100 rounded-full overflow-hidden">
            <div
              className={`h-full rounded-full transition-all duration-500 ${item.order.status === 'completed' ? 'bg-green-500' : 'bg-blue-500'}`}
              style={{ width: `${progress}%` }}
            />
          </div>
        </div>
      </div>

      {/* Installment list */}
      <div className="px-5">
        {item.installments.map(inst => (
          <InstallmentRow
            key={inst.id}
            inst={inst}
            onPay={handlePay}
            onPayWrong={(id) => handlePay(id, 1)} // $0.01 — guaranteed wrong
            paying={instState[inst.id]?.paying ?? false}
            result={instState[inst.id]?.result ?? null}
            isError={instState[inst.id]?.isError ?? false}
          />
        ))}
      </div>
    </div>
  )
}

// ── CreateOrderPanel ───────────────────────────────────────────────────────

interface CreateOrderPanelProps {
  onCreated: (order: OrderWithInstallments) => void
}

function CreateOrderPanel({ onCreated }: CreateOrderPanelProps) {
  const [merchantId,      setMerchantId]      = useState(MERCHANTS[0].id)
  const [customerId,      setCustomerId]       = useState(CUSTOMERS[0].id)
  const [amountDollars,   setAmountDollars]    = useState('100.00')
  const [numInstallments, setNumInstallments]  = useState(4)
  const [loading,         setLoading]          = useState(false)
  const [error,           setError]            = useState<string | null>(null)
  const [lastSplit,       setLastSplit]        = useState<number[] | null>(null)

  // Preview the split before submitting — runs the same algorithm as the
  // Go backend but in TypeScript, so the user sees it before sending.
  // This is purely informational; the backend re-calculates it authoritatively.
  function previewSplit(dollars: string, n: number) {
    const cents = Math.round(parseFloat(dollars || '0') * 100)
    if (cents <= 0 || n <= 0) { setLastSplit(null); return }
    const base = Math.floor(cents / n)
    const remainder = cents % n
    const split = Array.from({ length: n }, (_, i) => (i < remainder ? base + 1 : base))
    setLastSplit(split)
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault()
    setError(null)
    setLoading(true)
    const totalCents = Math.round(parseFloat(amountDollars) * 100)
    try {
      const result = await createOrder(merchantId, customerId, totalCents, numInstallments)
      onCreated(result)
    } catch (err) {
      setError((err as Error).message)
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="bg-white rounded-xl border border-gray-200 p-5">
      <h2 className="text-sm font-semibold text-gray-900 mb-4">Create Order</h2>

      <form onSubmit={handleSubmit} className="space-y-3">
        <div>
          <label className="block text-xs font-medium text-gray-600 mb-1">Merchant</label>
          <select
            value={merchantId}
            onChange={e => setMerchantId(e.target.value)}
            className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500"
          >
            {MERCHANTS.map(m => <option key={m.id} value={m.id}>{m.name}</option>)}
          </select>
        </div>

        <div>
          <label className="block text-xs font-medium text-gray-600 mb-1">Customer</label>
          <select
            value={customerId}
            onChange={e => setCustomerId(e.target.value)}
            className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500"
          >
            {CUSTOMERS.map(c => <option key={c.id} value={c.id}>{c.name}</option>)}
          </select>
        </div>

        <div>
          <label className="block text-xs font-medium text-gray-600 mb-1">Amount (USD)</label>
          <input
            type="number"
            min="0.01"
            step="0.01"
            value={amountDollars}
            onChange={e => { setAmountDollars(e.target.value); previewSplit(e.target.value, numInstallments) }}
            className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500"
          />
        </div>

        <div>
          <label className="block text-xs font-medium text-gray-600 mb-1">Installments</label>
          <div className="flex gap-2">
            {[2, 3, 4, 6].map(n => (
              <button
                key={n}
                type="button"
                onClick={() => { setNumInstallments(n); previewSplit(amountDollars, n) }}
                className={`flex-1 py-1.5 rounded-lg text-sm font-medium border transition-colors
                  ${numInstallments === n
                    ? 'bg-blue-600 text-white border-blue-600'
                    : 'bg-white text-gray-600 border-gray-300 hover:border-blue-400'}`}
              >
                {n}x
              </button>
            ))}
          </div>
        </div>

        {/* Live split preview — shows the algorithm output before the request fires */}
        {lastSplit && (
          <div className="bg-gray-50 rounded-lg p-3 border border-gray-200">
            <p className="text-xs font-medium text-gray-500 mb-2">Payment plan preview</p>
            <div className="flex gap-1.5 flex-wrap">
              {lastSplit.map((cents, i) => (
                <span key={i} className="text-xs bg-white border border-gray-200 rounded px-2 py-1 text-gray-700">
                  {formatCents(cents)}
                </span>
              ))}
            </div>
            <p className="text-xs text-gray-400 mt-2">
              Sum: {formatCents(lastSplit.reduce((a, b) => a + b, 0))} ={' '}
              {formatCents(Math.round(parseFloat(amountDollars || '0') * 100))} ✓
            </p>
          </div>
        )}

        {error && (
          <p className="text-xs text-red-600 bg-red-50 border border-red-200 rounded-lg px-3 py-2">{error}</p>
        )}

        <button
          type="submit"
          disabled={loading}
          className="w-full bg-blue-600 text-white rounded-lg px-4 py-2 text-sm font-medium hover:bg-blue-700 disabled:opacity-50 transition-colors"
        >
          {loading ? 'Creating…' : 'Create Order'}
        </button>
      </form>
    </div>
  )
}

// ── Legend ─────────────────────────────────────────────────────────────────

function Legend() {
  return (
    <div className="bg-amber-50 border border-amber-200 rounded-xl p-4 text-xs text-amber-800 space-y-1.5">
      <p className="font-semibold text-amber-900">How to trigger each scenario</p>
      <p><span className="font-medium text-green-700">Pay $X</span> — normal payment, installment flips to paid</p>
      <p><span className="font-medium text-amber-600">Wrong $</span> — sends $0.01 instead of the real amount → 422 Unprocessable</p>
      <p><span className="font-medium text-red-700">Pay again</span> — double payment on a paid installment → 409 Conflict</p>
      <p className="pt-1 text-amber-700">Pay all installments to watch the order flip from <strong>active</strong> → <strong>completed</strong>.</p>
    </div>
  )
}

// ── SimulatorPage ──────────────────────────────────────────────────────────

export default function SimulatorPage() {
  const navigate = useNavigate()
  const [orders, setOrders] = useState<OrderWithInstallments[]>([])

  function handleCreated(order: OrderWithInstallments) {
    // Prepend so the newest order appears at the top.
    setOrders(prev => [order, ...prev])
  }

  function handleUpdate(updated: OrderWithInstallments) {
    setOrders(prev => prev.map(o => o.order.id === updated.order.id ? updated : o))
  }

  return (
    <div className="min-h-screen bg-gray-50">
      <header className="bg-white border-b border-gray-200">
        <div className="max-w-6xl mx-auto px-6 py-4 flex items-center gap-3">
          <button
            onClick={() => navigate('/dashboard')}
            className="text-sm text-gray-500 hover:text-gray-900 transition-colors"
          >
            ← Dashboard
          </button>
          <span className="text-gray-300">/</span>
          <h1 className="text-base font-medium text-gray-900">BNPL Simulator</h1>
          <span className="text-xs bg-blue-50 text-blue-700 border border-blue-200 px-2 py-0.5 rounded-full">
            talks to port 8080
          </span>
        </div>
      </header>

      <main className="max-w-6xl mx-auto px-6 py-8">
        <div className="grid grid-cols-1 md:grid-cols-3 gap-6">

          {/* Left column: form + legend */}
          <div className="space-y-4">
            <CreateOrderPanel onCreated={handleCreated} />
            <Legend />
          </div>

          {/* Right column: live order cards */}
          <div className="md:col-span-2 space-y-4">
            {orders.length === 0 ? (
              <div className="bg-white rounded-xl border border-dashed border-gray-300 p-12 text-center text-gray-400">
                <p className="text-sm">No orders yet.</p>
                <p className="text-xs mt-1">Create one on the left to get started.</p>
              </div>
            ) : (
              orders.map(item => (
                <OrderCard
                  key={item.order.id}
                  item={item}
                  onUpdate={handleUpdate}
                />
              ))
            )}
          </div>

        </div>
      </main>
    </div>
  )
}
