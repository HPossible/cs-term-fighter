export function LoginPage() {
  const handleGoogleLogin = () => {
    const apiBase = (import.meta.env.VITE_API_BASE_URL as string | undefined)?.replace(/\/$/, '') || 'http://localhost:3001'
    window.location.href = `${apiBase}/auth/google`
  }

  return (
    <main className="min-h-screen flex items-center justify-center px-4">
      <section className="w-full max-w-md bg-white/5 border border-white/10 rounded-2xl p-8 shadow-2xl backdrop-blur-sm">
        <header className="text-center mb-8">
          <h1 className="text-2xl font-bold text-white tracking-tight">CS Term Fighter</h1>
          <p className="text-zinc-400 text-sm mt-2">Sign in with Google to start playing.</p>
        </header>

        <button
          type="button"
          onClick={handleGoogleLogin}
          className="w-full bg-white hover:bg-zinc-100 text-zinc-900 font-semibold py-3 rounded-xl text-sm transition-colors border border-white/10"
        >
          Continue with Google
        </button>

        <p className="text-center text-xs text-zinc-500 mt-4">Email/password sign-in is not enabled in this build.</p>
      </section>
    </main>
  )
}
