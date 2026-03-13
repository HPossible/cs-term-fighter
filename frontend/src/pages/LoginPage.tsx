import '../styles/login.css'
import chatgptIcon from '../assets/terms/chatgpt.png'
import claudeIcon from '../assets/terms/claude.png'
import cppIcon from '../assets/terms/c++.png'
import dockerIcon from '../assets/terms/docker.png'
import geminiIcon from '../assets/terms/gemini.png'
import gitIcon from '../assets/terms/git.png'
import javaIcon from '../assets/terms/java.png'
import pythonIcon from '../assets/terms/python.png'
import reactIcon from '../assets/terms/react.png'
import recursionIcon from '../assets/terms/recursion.png'

const PRODUCTION_BACKEND_BASE_URL = 'https://cs-term-fighter-backend.onrender.com'
const LOCAL_BACKEND_BASE_URL = 'http://localhost:3001'

function defaultApiBase(): string {
  if (typeof window !== 'undefined') {
    const host = window.location.hostname.toLowerCase()
    if (host === 'localhost' || host === '127.0.0.1') {
      return LOCAL_BACKEND_BASE_URL
    }
  }
  return PRODUCTION_BACKEND_BASE_URL
}

export function LoginPage() {
  const terms = [
    { name: 'PYTHON', src: pythonIcon },
    { name: 'GIT', src: gitIcon },
    { name: 'DOCKER', src: dockerIcon },
    { name: 'REACT', src: reactIcon },
    { name: 'CLAUDE', src: claudeIcon },
    { name: 'CHATGPT', src: chatgptIcon },
    { name: 'C++', src: cppIcon },
    { name: 'JAVA', src: javaIcon },
    { name: 'RECURSION', src: recursionIcon },
    { name: 'GEMINI', src: geminiIcon },
  ]

  const handleGoogleLogin = () => {
    const apiBase =
      (import.meta.env.VITE_API_BASE_URL as string | undefined)?.trim().replace(/\/+$/, '')
      || defaultApiBase()
    window.location.href = `${apiBase}/auth/google`
  }

  return (
    <main className="login-bg min-h-screen px-4 py-4 md:px-5 md:py-5">
      <section className="login-shell mx-auto grid h-[calc(100vh-2.5rem)] w-full max-w-[92vw] gap-6 p-4 md:grid-cols-2 md:gap-8 md:p-6">
        <div className="grid h-full grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-4 lg:grid-cols-5">
          {terms.map((term) => (
            <div key={term.name} className="pixel-tile flex flex-col items-center justify-center p-3 text-center">
              <img src={term.src} alt={term.name} className="pixel-img mx-auto h-26 w-26 object-contain" />
              <p className="pixel-font mt-3 text-[13px] font-bold tracking-wider text-[#2f2a1f]">
                {term.name}
              </p>
            </div>
          ))}
        </div>

        <div className="pixel-panel flex h-full flex-col justify-center p-6 md:p-10">
          <h1 className="pixel-font text-2xl uppercase leading-relaxed tracking-[0.03em] md:text-3xl">
            CS Term Fighter
          </h1>
          <p className="pixel-font mt-4 text-sm leading-relaxed md:text-base">
            Obtain CS terms, battle other players, and climb the leaderboard! Sign in with Google to start your journey as a CS Term Fighter!
          </p>
          <button
            type="button"
            onClick={handleGoogleLogin}
            className="pixel-button pixel-font mt-8 px-5 py-4 text-sm font-bold uppercase tracking-wider transition md:text-base"
          >
            Sign In With Google
          </button>
        </div>
      </section>
    </main>
  )
}
