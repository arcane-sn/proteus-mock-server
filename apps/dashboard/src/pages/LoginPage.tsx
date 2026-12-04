import { useState, type FormEvent } from "react"
import { Moon, Sun } from "lucide-react"
import { useAuth } from "@/lib/auth"
import { useTheme } from "@/lib/theme"
import { Button, Card, ErrorText, Input, Label } from "@/components/ui"
import { Wordmark } from "@/components/brand"

export function LoginPage() {
  const { login, register } = useAuth()
  const { dark, toggle } = useTheme()
  const [mode, setMode] = useState<"login" | "register">("login")
  const [email, setEmail] = useState("")
  const [password, setPassword] = useState("")
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)

  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await (mode === "login" ? login : register)(email, password)
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="relative flex min-h-screen flex-col items-center justify-center gap-8 p-4">
      <Button
        variant="ghost"
        size="icon"
        className="absolute top-4 right-4"
        onClick={toggle}
        aria-label={dark ? "Switch to light theme" : "Switch to dark theme"}
      >
        {dark ? <Sun size={18} /> : <Moon size={18} />}
      </Button>
      <Wordmark size={84} tagline className="max-sm:flex-col max-sm:text-center" />
      <Card className="w-full max-w-sm p-6 shadow-lg">
        <h1 className="text-lg font-semibold tracking-tight">{mode === "login" ? "Welcome back" : "Create your account"}</h1>
        <p className="mt-1 mb-5 text-sm text-muted-foreground">
          {mode === "login" ? "Log in to manage your mocks." : "Use at least 8 characters for the password."}
        </p>
        <form onSubmit={submit} className="space-y-4">
          <div>
            <Label>Email</Label>
            <Input
              type="email"
              required
              autoFocus
              autoComplete="email"
              placeholder="you@example.com"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </div>
          <div>
            <Label>Password</Label>
            <Input
              type="password"
              required
              autoComplete={mode === "login" ? "current-password" : "new-password"}
              minLength={mode === "register" ? 8 : undefined}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </div>
          <ErrorText error={error} />
          <Button type="submit" size="lg" className="w-full" disabled={busy}>
            {busy ? "Please wait…" : mode === "login" ? "Log in" : "Create account"}
          </Button>
        </form>
        <p className="mt-5 text-center text-sm text-muted-foreground">
          {mode === "login" ? "No account yet?" : "Have an account?"}{" "}
          <button
            type="button"
            className="cursor-pointer font-medium text-accent-text underline-offset-4 hover:underline"
            onClick={() => {
              setMode(mode === "login" ? "register" : "login")
              setError(null)
            }}
          >
            {mode === "login" ? "Register" : "Log in"}
          </button>
        </p>
      </Card>
    </div>
  )
}
