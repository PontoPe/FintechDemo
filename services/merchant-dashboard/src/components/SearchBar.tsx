import { useRef, type ChangeEvent } from 'react'

interface SearchBarProps {
  onSearch: (query: string) => void
  placeholder?: string
}

// DEBOUNCING: why it matters
//
// Without debouncing, typing "alice" fires 5 API requests:
//   a → al → ali → alic → alice
// The first 4 are immediately useless. At scale, this hammers the backend.
// It also causes "flickering" — each response arrives out of order and the
// results jump around as stale responses land.
//
// With debouncing, we wait 300ms after the last keystroke before firing.
// Type quickly → only one request. Pause → request fires.
//
// Implementation: useRef for the timer so changing it doesn't trigger a re-render.
// If we used useState, every keystroke would re-render the component twice
// (once for the new value, once to clear the old timer).
export default function SearchBar({ onSearch, placeholder = 'Search by customer name…' }: SearchBarProps) {
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  function handleChange(e: ChangeEvent<HTMLInputElement>) {
    const value = e.target.value

    // Cancel any pending debounced call before scheduling a new one.
    if (timerRef.current) clearTimeout(timerRef.current)

    timerRef.current = setTimeout(() => {
      onSearch(value.trim())
    }, 300)
  }

  return (
    <div className="relative">
      <div className="absolute inset-y-0 left-3 flex items-center pointer-events-none">
        <svg className="w-4 h-4 text-gray-400" fill="none" viewBox="0 0 24 24" stroke="currentColor">
          <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2}
            d="M21 21l-4.35-4.35M17 11A6 6 0 1 1 5 11a6 6 0 0 1 12 0z" />
        </svg>
      </div>
      <input
        type="text"
        onChange={handleChange}
        placeholder={placeholder}
        className="w-full pl-9 pr-4 py-2 border border-gray-300 rounded-lg text-sm focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-transparent"
      />
    </div>
  )
}
