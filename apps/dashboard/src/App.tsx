import { Link, Navigate, Route, Routes } from "react-router-dom"
import { LogOut, Moon, Sun } from "lucide-react"
import { useAuth } from "@/lib/auth"
import { useTheme } from "@/lib/theme"
import { Button, Skeleton } from "@/components/ui"
import { Logo, Wordmark } from "@/components/brand"
import { FeedbackProvider } from "@/components/feedback"
import { LoginPage } from "@/pages/LoginPage"
import { ProjectsPage } from "@/pages/ProjectsPage"
import { ProjectPage } from "@/pages/ProjectPage"

export function App() {
  const { status, logout } = useAuth()
  const { dark, toggle } = useTheme()

  if (status === "loading") {
    return (
      <div className="flex h-screen flex-col items-center justify-center gap-4">
        <Logo size={44} className="anim-pulse" />
        <Skeleton className="h-2 w-24" />
      </div>
    )
  }
  if (status === "out") {
    return (
      <FeedbackProvider>
        <LoginPage />
      </FeedbackProvider>
    )
  }

  return (
    <FeedbackProvider>
      <div className="flex h-screen flex-col">
        <a
          href="#main"
          className="sr-only focus:not-sr-only focus:absolute focus:top-2 focus:left-2 focus:z-[80] focus:rounded-lg focus:bg-primary focus:px-3 focus:py-2 focus:text-primary-foreground"
        >
          Skip to content
        </a>
        <header className="flex h-16 shrink-0 items-center justify-between border-b bg-card px-4 sm:px-7">
          <Link to="/" aria-label="Proteus home" className="rounded-lg">
            <Wordmark />
          </Link>
          <div className="flex items-center gap-1">
            <Button variant="ghost" size="icon" onClick={toggle} aria-label={dark ? "Switch to light theme" : "Switch to dark theme"}>
              {dark ? <Sun size={18} /> : <Moon size={18} />}
            </Button>
            <Button variant="ghost" onClick={logout}>
              <LogOut size={16} /> <span className="hidden sm:inline">Log out</span>
              <span className="sm:hidden sr-only">Log out</span>
            </Button>
          </div>
        </header>
        <main id="main" className="min-h-0 flex-1 overflow-y-auto">
          <Routes>
            <Route path="/" element={<ProjectsPage />} />
            <Route path="/projects/:id/*" element={<ProjectPage />} />
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </main>
      </div>
    </FeedbackProvider>
  )
}
