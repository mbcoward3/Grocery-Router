import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { RouterProvider } from '@tanstack/react-router'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { AuthGate } from './features/auth/auth-gate'
import { captureHandoff } from './features/recipe/handoff'
import { router } from './router'
import './styles.css'

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      refetchOnWindowFocus: false,
      retry: 1,
      staleTime: 30_000,
    },
    mutations: { retry: 0 },
  },
})

// Keep a recipe handed off from another page before anything (such as signing in) navigates.
captureHandoff()

const root = document.getElementById('root')
if (!root) throw new Error('Missing application root')

createRoot(root).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <AuthGate>
        <RouterProvider router={router} context={{ queryClient }} />
      </AuthGate>
    </QueryClientProvider>
  </StrictMode>,
)
