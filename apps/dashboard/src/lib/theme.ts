import { useState } from "react"

export function useTheme() {
  const [dark, setDark] = useState(() => document.documentElement.classList.contains("dark"))
  const toggle = () => {
    const next = !dark
    document.documentElement.classList.toggle("dark", next)
    document.querySelector('meta[name="theme-color"]')?.setAttribute("content", next ? "#0B0D12" : "#F7F7FA")
    localStorage.setItem("theme", next ? "dark" : "light")
    setDark(next)
  }
  return { dark, toggle }
}
