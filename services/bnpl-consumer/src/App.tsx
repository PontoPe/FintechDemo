import { useState } from 'react'
import { createOrder, payInstallment } from './api/bnpl'
import type { BnplInstallment, OrderWithInstallments } from './api/bnpl'

// ─── Seed data constants ──────────────────────────────────────────────────────
// These UUIDs come directly from scripts/seed.sql so they match what the
// BNPL engine has in Postgres.
const MERCHANT_ID = 'a1111111-1111-1111-1111-111111111111' // Acme Electronics

const CUSTOMERS = [
  { id: 'c1111111-1111-1111-1111-111111111111', name: 'Alice', emoji: '👩' },
  { id: 'c2222222-2222-2222-2222-222222222222', name: 'Bob',   emoji: '👨' },
  { id: 'c3333333-3333-3333-3333-333333333333', name: 'Carol', emoji: '🧑' },
]

// ─── Fake product catalog ─────────────────────────────────────────────────────
interface Product {
  id: string
  name: string
  description: string
  priceCents: number
  emoji: string
  category: string
}

const PRODUCTS: Product[] = [
  { id: 'p1', name: 'Wireless Headphones', description: 'Active noise cancellation, 30-hour battery', priceCents: 19999, emoji: '🎧', category: 'Audio' },
  { id: 'p2', name: 'Mechanical Keyboard', description: 'Tactile switches, RGB backlight, TKL layout', priceCents: 14999, emoji: '⌨️', category: 'Peripherals' },
  { id: 'p3', name: '4K Webcam', description: 'Auto-focus, built-in ring light, wide-angle lens', priceCents: 8999, emoji: '📸', category: 'Cameras' },
  { id: 'p4', name: 'USB-C Hub', description: '7-in-1: HDMI, 3× USB-A, SD card, PD charging', priceCents: 4999, emoji: '🔌', category: 'Accessories' },
  { id: 'p5', name: 'Monitor Arm', description: 'Full-motion, cable management, VESA 75/100', priceCents: 7499, emoji: '🖥️', category: 'Accessories' },
  { id: 'p6', name: 'LED Desk Lamp', description: 'Wireless charging base, 5 colour temperatures', priceCents: 3499, emoji: '💡', category: 'Lighting' },
]

// ─── Helpers ──────────────────────────────────────────────────────────────────
function formatCents(cents: number): string {
  return `$${(cents / 100).toFixed(2)}`
}

// Mirrors the backend's payment-splitting algorithm so the preview is accurate.
// installments[0] gets any remainder from integer division.
function splitPreview(totalCents: number, n: number): number[] {
  const base = Math.floor(totalCents / n)
  const remainder = totalCents % n
  return Array.from({ length: n }, (_, i) => (i === 0 ? base + remainder : base))
}

// ─── View types ───────────────────────────────────────────────────────────────
type View = 'store' | 'checkout' | 'payment'

// ─── Store view ───────────────────────────────────────────────────────────────
interface StoreViewProps {
  onBuy: (product: Product) => void
}

function StoreView({ onBuy }: StoreViewProps) {
  return (
    <div className="max-w-5xl mx-auto px-6 py-10">
      {/* Hero */}
      <div className="text-center mb-10">
        <h1 className="text-3xl font-bold text-gray-900">Acme Electronics</h1>
        <p className="text-gray-500 mt-1">Pay in installments — no interest, no fees</p>
        <div className="mt-3 inline-flex items-center gap-2 bg-indigo-50 text-indigo-700 text-sm font-medium px-4 py-2 rounded-full">
          <span>✨</span>
          <span>Split any purchase into 2, 3, 4, or 6 payments</span>
        </div>
      </div>

      {/* Product grid */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-5">
        {PRODUCTS.map((p) => {
          const installment4 = splitPreview(p.priceCents, 4)[0]
          return (
            <div
              key={p.id}
              className="bg-white rounded-2xl border border-gray-200 p-5 flex flex-col hover:shadow-md transition-shadow"
            >
              {/* Product emoji / image area */}
              <div className="h-28 bg-gray-50 rounded-xl flex items-center justify-center text-6xl mb-4">
                {p.emoji}
              </div>

              <span className="text-xs text-indigo-600 font-semibold uppercase tracking-wide">
                {p.category}
              </span>
              <h2 className="text-base font-semibold text-gray-900 mt-0.5">{p.name}</h2>
              <p className="text-sm text-gray-500 mt-1 flex-1">{p.description}</p>

              <div className="mt-4 pt-4 border-t border-gray-100">
                <div className="flex items-baseline justify-between">
                  <span className="text-xl font-bold text-gray-900">
                    {formatCents(p.priceCents)}
                  </span>
                  <span className="text-sm text-indigo-600 font-medium">
                    or 4× {formatCents(installment4)}
                  </span>
                </div>
                <button
                  onClick={() => onBuy(p)}
                  className="mt-3 w-full bg-indigo-600 hover:bg-indigo-700 text-white text-sm font-semibold py-2.5 rounded-xl transition-colors"
                >
                  Buy now
                </button>
              </div>
            </div>
          )
        })}
      </div>
    </div>
  )
}

// ─── Checkout view ────────────────────────────────────────────────────────────
interface CheckoutViewProps {
  product: Product
  onConfirm: (customerId: string, numInstallments: number) => void
  onBack: () => void
  loading: boolean
  error: string | null
}

function CheckoutView({ product, onConfirm, onBack, loading, error }: CheckoutViewProps) {
  const [customerId, setCustomerId] = useState(CUSTOMERS[0].id)
  const [numInstallments, setNumInstallments] = useState(4)

  const splits = splitPreview(product.priceCents, numInstallments)

  return (
    <div className="max-w-lg mx-auto px-6 py-10">
      {/* Back */}
      <button
        onClick={onBack}
        className="text-sm text-gray-500 hover:text-gray-800 flex items-center gap-1 mb-6 transition-colors"
      >
        ← Back to store
      </button>

      <h1 className="text-2xl font-bold text-gray-900 mb-6">Checkout</h1>

      {/* Product summary */}
      <div className="bg-gray-50 rounded-2xl p-4 flex items-center gap-4 mb-6">
        <div className="text-4xl">{product.emoji}</div>
        <div className="flex-1">
          <div className="font-semibold text-gray-900">{product.name}</div>
          <div className="text-sm text-gray-500">{product.description}</div>
        </div>
        <div className="text-lg font-bold text-gray-900">{formatCents(product.priceCents)}</div>
      </div>

      {/* Customer selector */}
      <div className="mb-6">
        <label className="block text-sm font-semibold text-gray-700 mb-2">
          Who's shopping?
        </label>
        <div className="flex gap-3">
          {CUSTOMERS.map((c) => (
            <button
              key={c.id}
              onClick={() => setCustomerId(c.id)}
              className={`flex-1 py-3 rounded-xl border-2 text-center transition-all ${
                customerId === c.id
                  ? 'border-indigo-500 bg-indigo-50 text-indigo-700'
                  : 'border-gray-200 bg-white text-gray-600 hover:border-gray-300'
              }`}
            >
              <div className="text-2xl">{c.emoji}</div>
              <div className="text-sm font-medium mt-1">{c.name}</div>
            </button>
          ))}
        </div>
      </div>

      {/* Installment picker */}
      <div className="mb-6">
        <label className="block text-sm font-semibold text-gray-700 mb-2">
          How many payments?
        </label>
        <div className="grid grid-cols-4 gap-2">
          {[2, 3, 4, 6].map((n) => {
            const amt = splitPreview(product.priceCents, n)[0]
            return (
              <button
                key={n}
                onClick={() => setNumInstallments(n)}
                className={`py-3 px-2 rounded-xl border-2 text-center transition-all ${
                  numInstallments === n
                    ? 'border-indigo-500 bg-indigo-50'
                    : 'border-gray-200 bg-white hover:border-gray-300'
                }`}
              >
                <div className={`text-lg font-bold ${numInstallments === n ? 'text-indigo-700' : 'text-gray-800'}`}>
                  {n}×
                </div>
                <div className={`text-xs mt-0.5 ${numInstallments === n ? 'text-indigo-600' : 'text-gray-500'}`}>
                  {formatCents(amt)}
                </div>
              </button>
            )
          })}
        </div>
      </div>

      {/* Payment schedule preview */}
      <div className="bg-white border border-gray-200 rounded-2xl p-4 mb-6">
        <div className="text-sm font-semibold text-gray-700 mb-3">Payment schedule</div>
        {splits.map((amount, i) => (
          <div key={i} className="flex justify-between text-sm py-1.5 border-b border-gray-50 last:border-0">
            <span className="text-gray-600">
              {i === 0 ? '📅 Today' : `📅 Payment ${i + 1}`}
            </span>
            <span className={`font-semibold ${i === 0 ? 'text-indigo-700' : 'text-gray-700'}`}>
              {formatCents(amount)}
            </span>
          </div>
        ))}
        <div className="flex justify-between text-sm pt-2 mt-1 border-t border-gray-200">
          <span className="font-semibold text-gray-900">Total</span>
          <span className="font-semibold text-gray-900">{formatCents(product.priceCents)}</span>
        </div>
      </div>

      {error && (
        <div className="bg-red-50 border border-red-200 text-red-700 text-sm rounded-xl px-4 py-3 mb-4">
          {error}
        </div>
      )}

      <button
        onClick={() => onConfirm(customerId, numInstallments)}
        disabled={loading}
        className="w-full bg-indigo-600 hover:bg-indigo-700 disabled:bg-indigo-300 text-white font-semibold py-3.5 rounded-xl transition-colors text-base"
      >
        {loading ? 'Creating order…' : `Pay ${formatCents(splits[0])} today`}
      </button>
      <p className="text-xs text-gray-400 text-center mt-3">
        No interest · No fees · Cancel anytime
      </p>
    </div>
  )
}

// ─── Payment view ─────────────────────────────────────────────────────────────
interface PaymentViewProps {
  orderData: OrderWithInstallments
  onRefresh: (updated: OrderWithInstallments) => void
  onDone: () => void
}

function PaymentView({ orderData, onRefresh, onDone }: PaymentViewProps) {
  const { order, installments } = orderData
  const [paying, setPaying] = useState<string | null>(null) // installment id being paid
  const [error, setError] = useState<string | null>(null)

  const paidCount = installments.filter((i) => i.status === 'paid').length
  const totalCount = installments.length
  const allPaid = paidCount === totalCount

  async function handlePay(inst: BnplInstallment) {
    setPaying(inst.id)
    setError(null)
    try {
      const result = await payInstallment(inst.id, inst.amount_cents)
      // Merge the updated installment back into the list
      const updatedInstallments = installments.map((i) =>
        i.id === inst.id ? result.installment : i,
      )
      onRefresh({ order: result.order, installments: updatedInstallments })
    } catch (err: unknown) {
      const e = err as Error
      setError(e.message)
    } finally {
      setPaying(null)
    }
  }

  if (allPaid) {
    return (
      <div className="max-w-lg mx-auto px-6 py-10 text-center">
        <div className="text-7xl mb-6">🎉</div>
        <h1 className="text-2xl font-bold text-gray-900">All paid off!</h1>
        <p className="text-gray-500 mt-2">
          You've completed all {totalCount} payments for{' '}
          <span className="font-semibold">{formatCents(order.total_cents)}</span>.
        </p>
        <div className="mt-4 bg-green-50 border border-green-200 text-green-700 text-sm rounded-xl px-4 py-3">
          Order <code className="font-mono text-xs">{order.id.slice(0, 8)}…</code> is now{' '}
          <span className="font-semibold">completed</span>.
        </div>
        <button
          onClick={onDone}
          className="mt-8 bg-indigo-600 hover:bg-indigo-700 text-white font-semibold py-3 px-8 rounded-xl transition-colors"
        >
          Back to store
        </button>
      </div>
    )
  }

  return (
    <div className="max-w-lg mx-auto px-6 py-10">
      <div className="mb-6">
        <h1 className="text-2xl font-bold text-gray-900">Your payments</h1>
        <p className="text-sm text-gray-500 mt-1">
          Order <code className="font-mono text-xs bg-gray-100 px-1 py-0.5 rounded">{order.id.slice(0, 8)}…</code>
        </p>
      </div>

      {/* Progress bar */}
      <div className="mb-6">
        <div className="flex justify-between text-sm text-gray-600 mb-1.5">
          <span>{paidCount} of {totalCount} paid</span>
          <span className="font-semibold text-indigo-700">
            {formatCents(order.total_cents)} total
          </span>
        </div>
        <div className="h-2.5 bg-gray-100 rounded-full overflow-hidden">
          <div
            className="h-full bg-indigo-500 rounded-full transition-all duration-500"
            style={{ width: `${(paidCount / totalCount) * 100}%` }}
          />
        </div>
      </div>

      {/* Installment cards */}
      <div className="space-y-3 mb-6">
        {installments.map((inst, i) => {
          const isPaid = inst.status === 'paid'
          const isNext = !isPaid && installments.slice(0, i).every((x) => x.status === 'paid')
          const isLoading = paying === inst.id

          return (
            <div
              key={inst.id}
              className={`rounded-2xl border p-4 flex items-center gap-4 transition-all ${
                isPaid
                  ? 'bg-green-50 border-green-200'
                  : isNext
                  ? 'bg-white border-indigo-200 shadow-sm'
                  : 'bg-gray-50 border-gray-200'
              }`}
            >
              {/* Status icon */}
              <div
                className={`w-10 h-10 rounded-full flex items-center justify-center text-lg shrink-0 ${
                  isPaid ? 'bg-green-100' : isNext ? 'bg-indigo-100' : 'bg-gray-100'
                }`}
              >
                {isPaid ? '✅' : isNext ? '💳' : '🔒'}
              </div>

              <div className="flex-1 min-w-0">
                <div className="text-sm font-semibold text-gray-900">
                  Payment {inst.installment_num}
                </div>
                <div className="text-xs text-gray-500">
                  Due {new Date(inst.due_date).toLocaleDateString('en-US', {
                    month: 'short', day: 'numeric', year: 'numeric',
                  })}
                </div>
                {isPaid && inst.paid_at && (
                  <div className="text-xs text-green-600 mt-0.5">
                    Paid {new Date(inst.paid_at).toLocaleDateString('en-US', {
                      month: 'short', day: 'numeric',
                    })}
                  </div>
                )}
              </div>

              <div className="text-right">
                <div className={`text-base font-bold ${isPaid ? 'text-green-700' : 'text-gray-900'}`}>
                  {formatCents(inst.amount_cents)}
                </div>
                {isNext && !isPaid && (
                  <button
                    onClick={() => handlePay(inst)}
                    disabled={isLoading}
                    className="mt-1.5 bg-indigo-600 hover:bg-indigo-700 disabled:bg-indigo-300 text-white text-xs font-semibold py-1.5 px-3 rounded-lg transition-colors"
                  >
                    {isLoading ? '…' : 'Pay now'}
                  </button>
                )}
              </div>
            </div>
          )
        })}
      </div>

      {error && (
        <div className="bg-red-50 border border-red-200 text-red-700 text-sm rounded-xl px-4 py-3">
          {error}
        </div>
      )}

      <button
        onClick={onDone}
        className="w-full mt-2 text-sm text-gray-400 hover:text-gray-600 py-2 transition-colors"
      >
        ← Back to store
      </button>
    </div>
  )
}

// ─── Root App ─────────────────────────────────────────────────────────────────
export default function App() {
  const [view, setView] = useState<View>('store')
  const [selectedProduct, setSelectedProduct] = useState<Product | null>(null)
  const [orderData, setOrderData] = useState<OrderWithInstallments | null>(null)
  const [checkoutLoading, setCheckoutLoading] = useState(false)
  const [checkoutError, setCheckoutError] = useState<string | null>(null)

  function handleBuy(product: Product) {
    setSelectedProduct(product)
    setCheckoutError(null)
    setView('checkout')
  }

  async function handleConfirm(customerId: string, numInstallments: number) {
    if (!selectedProduct) return
    setCheckoutLoading(true)
    setCheckoutError(null)
    try {
      const data = await createOrder(
        MERCHANT_ID,
        customerId,
        selectedProduct.priceCents,
        numInstallments,
      )
      setOrderData(data)
      setView('payment')
    } catch (err: unknown) {
      const e = err as Error
      setCheckoutError(e.message)
    } finally {
      setCheckoutLoading(false)
    }
  }

  function handleDone() {
    setView('store')
    setSelectedProduct(null)
    setOrderData(null)
    setCheckoutError(null)
  }

  return (
    <div className="min-h-screen bg-gray-50">
      {/* Top nav */}
      <nav className="bg-white border-b border-gray-200 sticky top-0 z-10">
        <div className="max-w-5xl mx-auto px-6 h-14 flex items-center justify-between">
          <button
            onClick={handleDone}
            className="text-base font-bold text-indigo-600 hover:text-indigo-800 transition-colors"
          >
            ⚡ Acme Pay
          </button>
          <span className="text-xs text-gray-400">Consumer demo · port 5174</span>
        </div>
      </nav>

      {/* Views */}
      {view === 'store' && <StoreView onBuy={handleBuy} />}

      {view === 'checkout' && selectedProduct && (
        <CheckoutView
          product={selectedProduct}
          onConfirm={handleConfirm}
          onBack={() => setView('store')}
          loading={checkoutLoading}
          error={checkoutError}
        />
      )}

      {view === 'payment' && orderData && (
        <PaymentView
          orderData={orderData}
          onRefresh={setOrderData}
          onDone={handleDone}
        />
      )}
    </div>
  )
}
