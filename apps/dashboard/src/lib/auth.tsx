import { createContext, useContext, useEffect, useState, type ReactNode } from "react"
import { useQueryClient } from "@tanstack/react-query"
import * as api from "@/lib/api"

type AuthState = {
  status: "loading" | "in" | "out"
  login: (email: string, password: string) => Promise<void>
  register: (email: string, password: string) => Promise<void>
  logout: () => Promise<void>
}

const Ctx = createContext<AuthState | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [status, setStatus] = useState<AuthState["status"]>("loading")
  const qc = useQueryClient()

  useEffect(() => {
    api.setSessionLostHandler(() => {
      qc.clear()
      setStatus("out")
    })
    // Restore the session from the refresh cookie.
    api.refresh().then((ok) => setStatus(ok ? "in" : "out"))
  }, [qc])

  const value: AuthState = {
    status,
    login: async (email, password) => {
      await api.login(email, password)
      setStatus("in")
    },
    register: async (email, password) => {
      await api.register(email, password)
      await api.login(email, password)
      setStatus("in")
    },
    logout: async () => {
      await api.logout()
      qc.clear()
      setStatus("out")
    },
  }
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>
}

export function useAuth() {
  const v = useContext(Ctx)
  if (!v) throw new Error("useAuth outside AuthProvider")
  return v
}
