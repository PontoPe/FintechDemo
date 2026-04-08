import { useState, useEffect } from 'react'
import { useNavigate } from 'react-router-dom'
import { useAuth } from '../auth/AuthContext'
import { getStats, getTransactions } from '../api/client'
import type { DashboardStats, Transaction } from '../api/types'
import StatsCards from '../components/StatsCards'
import TransactionTable from '../components/TransactionTable'
import SearchBar from '../components/SearchBar'

export default function DashboardPage() {
  const { auth, logout } = useAuth()
  const navigate = useNavigate()

  const [stats, setStats] = useState<DashboardStats | null>(null)
  const [transactions, setTransactions] = useState<Transaction[]>([])
  const [loadingStats, setLoadingStats] = useState(true)
  const [loadingTxs, setLoadingTxs] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [searchQuery, setSearchQuery] = useState('')

  // Fetch stats once on mount.
  // useEffect with an empty dependency array [] runs once after the first render.
  // This is the React equivalent of "do this on page load".
  useEffect(() => {
    if (!auth) return
    getStats(auth.token)
      .then(setStats)
      .catch((err) => setError(err.message))
      .finally(() => setLoadingStats(false))
  }, [auth])

  // Fetch transactions whenever searchQuery changes.
  // The debounce in SearchBar means this effect only runs 300ms after
  // the user stops typing — not on every keystroke.
  useEffect(() => {
    if (!auth) return
    getTransactions(auth.token, { q: searchQuery || undefined })
      .then((res) => {
        setTransactions(res.transactions)
        setLoadingTxs(false)
      })
      .catch((err) => {
        setError(err.message)
        setLoadingTxs(false)
      })
  }, [auth, searchQuery])

  return (
    <div className="min-h-screen bg-gray-50">
      {/* Header */}
      <header className="bg-white border-b border-gray-200">
        <div className="max-w-6xl mx-auto px-6 py-4 flex items-center justify-between">
          <div>
            <h1 className="text-lg font-semibold text-gray-900">Merchant Dashboard</h1>
            <p className="text-sm text-gray-500">{auth?.name}</p>
          </div>
          <div className="flex items-center gap-4">
            <button
              onClick={() => navigate('/simulator')}
              className="text-sm text-blue-600 hover:text-blue-800 font-medium transition-colors"
            >
              Simulator
            </button>
            <button
              onClick={logout}
              className="text-sm text-gray-500 hover:text-gray-900 transition-colors"
            >
              Sign out
            </button>
          </div>
        </div>
      </header>

      <main className="max-w-6xl mx-auto px-6 py-8 space-y-6">
        {error && (
          <div className="bg-red-50 border border-red-200 text-red-700 text-sm rounded-lg px-4 py-3">
            {error}
          </div>
        )}

        {/* Stats */}
        {loadingStats ? (
          <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
            {Array.from({ length: 4 }).map((_, i) => (
              <div key={i} className="rounded-xl border border-gray-200 p-5 h-20 animate-pulse bg-gray-100" />
            ))}
          </div>
        ) : stats ? (
          <StatsCards stats={stats} />
        ) : null}

        {/* Transactions */}
        <div className="space-y-3">
          <div className="flex items-center justify-between gap-4">
            <h2 className="text-base font-medium text-gray-900">Transactions</h2>
            <div className="w-72">
              {/* SearchBar calls onSearch after 300ms debounce.
                  Setting searchQuery triggers the useEffect above, which re-fetches. */}
              <SearchBar onSearch={setSearchQuery} />
            </div>
          </div>
          <TransactionTable transactions={transactions} loading={loadingTxs} />
        </div>
      </main>
    </div>
  )
}
