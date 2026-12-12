import { useEffect, useState } from "react";
import type { FormEvent } from "react";
import { requestCode, verifyCode } from "./cabinet.ts";
import type { Challenge, Session } from "./cabinet.ts";
import { Input } from "./Input.tsx";
import { Failure } from "./ui.tsx";

export default function Login({
  onLogin,
  message,
  register = false,
}: {
  onLogin: (session: Session) => void;
  message: string;
  register?: boolean;
}) {
  const [registering, setRegistering] = useState(register);
  const [name, setName] = useState("");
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
      setChallenge(await requestCode(email.trim(), registering ? name.trim() : undefined));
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
      onLogin(
        await verifyCode(
          challenge.challenge_id,
          code,
          registering ? "register" : "login",
          name.trim(),
        ),
      );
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
        <h1>
          {challenge ? "Проверьте почту" : registering ? "Регистрация" : "Вход"}
        </h1>
        <p>
          {challenge
            ? "Отправили код на " + email + ". Введите его, чтобы продолжить."
            : registering
              ? "Укажите имя и почту, чтобы создать аккаунт и сохранить своего бота."
              : "Войдите по электронной почте, чтобы управлять ботами и заявками."}
        </p>
        {message && <p role="status">{message}</p>}
        <form onSubmit={(event) => void submit(event)} className="screen-form">
          <fieldset disabled={busy}>
            {registering && (
              <label className="field">
                Ваше имя
                <Input
                  required
                  maxLength={100}
                  autoComplete="name"
                  value={name}
                  onChange={(event) => setName(event.target.value)}
                />
              </label>
            )}
            {challenge ? (
              <label className="field">
                Код из письма
                <Input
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
                <Input
                  type="email"
                  maxLength={254}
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
        <p>
          {registering ? "Уже есть аккаунт?" : "Ещё нет аккаунта?"}{" "}
          <button
            className="text-button"
            disabled={busy}
            onClick={() => {
              setRegistering(!registering);
              setError(undefined);
            }}
          >
            {registering ? "Войти" : "Зарегистрироваться"}
          </button>
        </p>
      </section>
    </main>
  );
}
