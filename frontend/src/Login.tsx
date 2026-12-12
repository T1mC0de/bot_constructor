import { useEffect, useState } from "react";
import type { FormEvent } from "react";
import { requestCode, verifyCode } from "./cabinet.ts";
import type { Challenge, Session } from "./cabinet.ts";
import { Failure } from "./ui.tsx";

export default function Login({
  onLogin,
  message,
}: {
  onLogin: (session: Session) => void;
  message: string;
}) {
  const [email, setEmail] = useState("");
  const [code, setCode] = useState("");
  const [challenge, setChallenge] = useState<Challenge>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  const [resendAt, setResendAt] = useState(0);
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, []);
  async function send() {
    setBusy(true);
    setError(undefined);
    try {
      setChallenge(await requestCode(email.trim()));
      setResendAt(Date.now() + 60000);
      setCode("");
    } catch (failure) {
      setError(failure);
    } finally {
      setBusy(false);
    }
  }
  async function submit(event: FormEvent) {
    event.preventDefault();
    if (!challenge) {
      await send();
      return;
    }
    setBusy(true);
    setError(undefined);
    try {
      onLogin(await verifyCode(challenge.challenge_id, code));
    } catch (failure) {
      setError(failure);
    } finally {
      setBusy(false);
    }
  }
  const expired = challenge && now >= Date.parse(challenge.expires_at);
  const remaining = Math.max(0, Math.ceil((resendAt - now) / 1000));
  return (
    <main className="login-page">
      <section className="ui-card login-card">
        <h1>{challenge ? "Проверьте почту" : "Вход или регистрация"}</h1>
        <p>
          {challenge
            ? "Отправили код на " + email + ". Введите его, чтобы продолжить."
            : "Войдите по электронной почте, чтобы сохранить бота и получать заявки."}
        </p>
        {message && <p role="status">{message}</p>}
        <form onSubmit={(event) => void submit(event)} className="screen-form">
          <fieldset disabled={busy}>
            {challenge ? (
              <label className="field">
                Код из письма
                <input
                  autoComplete="one-time-code"
                  inputMode="numeric"
                  pattern="[0-9]{6}"
                  maxLength={6}
                  required
                  value={code}
                  onChange={(event) => setCode(event.target.value)}
                />
              </label>
            ) : (
              <label className="field">
                Электронная почта
                <input
                  type="email"
                  autoComplete="email"
                  required
                  value={email}
                  onChange={(event) => setEmail(event.target.value)}
                />
              </label>
            )}
            <button
              className="primary"
              type="submit"
              disabled={Boolean(expired)}
            >
              {busy
                ? "Подождите…"
                : challenge
                  ? "Подтвердить и войти"
                  : "Получить код"}
            </button>
          </fieldset>
        </form>
        {expired && (
          <p className="error" role="alert">
            Срок действия кода истёк. Запросите новый.
          </p>
        )}
        {challenge && (
          <div className="action-row">
            <button
              disabled={busy || remaining > 0}
              onClick={() => void send()}
            >
              {remaining
                ? "Отправить снова через " + remaining + " с"
                : "Отправить код снова"}
            </button>
            <button
              disabled={busy}
              onClick={() => {
                setChallenge(undefined);
                setCode("");
                setError(undefined);
              }}
            >
              Изменить почту
            </button>
          </div>
        )}
        {error !== undefined && <Failure error={error} />}
      </section>
    </main>
  );
}
