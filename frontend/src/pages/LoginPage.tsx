import { useState, type FormEvent } from 'react';
import { AlertCircle, LockKeyhole } from 'lucide-react';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { useAuth } from '@/services/auth';

export default function LoginPage() {
  const { login, error: startupError } = useAuth();
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);
    setBusy(true);
    try {
      await login(password);
      setPassword('');
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Sign in failed. Please try again.');
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="flex min-h-screen items-center justify-center bg-base p-6">
      <Card className="w-full max-w-sm">
        <div className="mb-6 flex items-center gap-3">
          <div className="rounded-xl bg-violet-500/10 p-2.5"><LockKeyhole className="h-5 w-5 text-violet-400" /></div>
          <div>
            <h1 className="text-lg font-semibold text-slate-100">SENTINEL</h1>
            <p className="text-xs text-slate-500">Administrator sign in</p>
          </div>
        </div>
        {(error || startupError) && (
          <div role="alert" className="mb-4 flex gap-2 rounded-lg border border-rose-500/20 bg-rose-500/10 p-3 text-sm text-rose-300">
            <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
            <span>{error ?? startupError}</span>
          </div>
        )}
        <form onSubmit={submit} className="space-y-4">
          <label className="block text-xs font-medium text-slate-400" htmlFor="admin-password">Administrator credential</label>
          <input
            id="admin-password"
            type="password"
            autoComplete="current-password"
            required
            value={password}
            onChange={(event) => setPassword(event.target.value)}
            className="h-10 w-full rounded-lg border border-line bg-base px-3 text-sm text-slate-200 focus:border-accent focus:outline-none"
          />
          <Button type="submit" disabled={busy || !password} className="w-full">
            {busy ? 'Signing in…' : 'Sign in'}
          </Button>
        </form>
      </Card>
    </main>
  );
}
