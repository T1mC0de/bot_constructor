import { Input } from "./Input.tsx";
import { useCallback, useEffect, useState } from "react";
import { CabinetAPI } from "./cabinet.ts";
import type { TelegramLink, User } from "./cabinet.ts";
import { Failure, Loading } from "./ui.tsx";
import { useLoad } from "./useLoad.ts";

export function TelegramBinding({
  api,
  user,
  onLinked,
}: {
  api: CabinetAPI;
  user: User;
  onLinked: (user: User) => void;
}) {
  const [link, setLink] = useState<TelegramLink>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  useEffect(() => {
    if (!link || user.telegram_id) return;
    let cancelled = false;
    let timer: number;
    async function poll() {
      try {
        const profile = await api.profile();
        if (cancelled) return;
        onLinked(profile);
        if (profile.telegram_id) return;
        if (link && Date.parse(link.expires_at) <= Date.now()) {
          const next = await api.telegramLink();
          if (!cancelled) setLink(next);
        }
        if (!cancelled) setError(undefined);
      } catch (failure) {
        if (!cancelled) setError(failure);
      }
      if (!cancelled) timer = window.setTimeout(() => void poll(), 3000);
    }
    timer = window.setTimeout(() => void poll(), 3000);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [api, link, user.telegram_id, onLinked]);
  async function connect() {
    setBusy(true);
    setError(undefined);
    try {
      setLink(await api.telegramLink());
    } catch (failure) {
      setError(failure);
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="ui-card connection">
      <h2>Ваш Telegram</h2>
      {user.telegram_id ? (
        <p className="success-text">Telegram подтверждён</p>
      ) : (
        <>
          <p>
            Откройте нашего менеджера и нажмите Start, чтобы подтвердить свой
            Telegram-аккаунт.
          </p>
          {link ? (
            <a
              className="button-link primary-link"
              href={link.url}
              target="_blank"
              rel="noopener noreferrer"
            >
              Открыть менеджера в Telegram ↗
            </a>
          ) : (
            <button disabled={busy} onClick={() => void connect()}>
              {busy ? "Подождите…" : "Подтвердить Telegram"}
            </button>
          )}
          {link && (
            <p className="hint">
              После нажатия Start подтверждение появится здесь автоматически.
            </p>
          )}
        </>
      )}
      {error !== undefined && <Failure error={error} />}
    </section>
  );
}
export default function Account({
  api,
  onUser,
  onLogout,
}: {
  api: CabinetAPI;
  onUser: (user: User) => void;
  onLogout: () => Promise<void>;
}) {
  const load = useLoad(useCallback(() => api.profile(), [api]));
  if (load.loading) return <Loading />;
  if (load.error !== undefined)
    return <Failure error={load.error} retry={load.reload} />;
  return load.data ? (
    <AccountForm
      api={api}
      initial={load.data}
      onUser={onUser}
      onLogout={onLogout}
    />
  ) : null;
}
function AccountForm({
  api,
  initial,
  onUser,
  onLogout,
}: {
  api: CabinetAPI;
  initial: User;
  onUser: (user: User) => void;
  onLogout: () => Promise<void>;
}) {
  const [user, setUser] = useState(initial);
  const [name, setName] = useState(initial.name);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  const [notice, setNotice] = useState("");
  const linked = useCallback(
    (profile: User) => {
      setUser(profile);
      onUser(profile);
    },
    [onUser],
  );
  async function save() {
    setBusy(true);
    setError(undefined);
    setNotice("");
    try {
      const profile = await api.updateProfile(name.trim());
      setUser(profile);
      onUser(profile);
      setNotice("Имя сохранено");
    } catch (failure) {
      setError(failure);
    } finally {
      setBusy(false);
    }
  }
  async function logout() {
    setBusy(true);
    setError(undefined);
    try {
      await onLogout();
    } catch (failure) {
      setError(failure);
      setBusy(false);
    }
  }
  return (
    <>
      <h1>Аккаунт</h1>
      <form
        className="screen-form ui-card"
        onSubmit={(event) => {
          event.preventDefault();
          void save();
        }}
      >
        <fieldset disabled={busy}>
          <label className="field">
            Имя
            <Input
              value={name}
              maxLength={100}
              onChange={(event) => setName(event.target.value)}
              autoComplete="name"
            />
          </label>
          <label className="field">
            Электронная почта
            <Input value={user.email} type="email" readOnly />
          </label>
          <div className="action-row">
            <button type="submit" className="primary">
              Сохранить
            </button>
            <button type="button" onClick={() => void logout()}>
              Выйти из аккаунта
            </button>
          </div>
        </fieldset>
        {notice && (
          <p className="notice" role="status">
            {notice}
          </p>
        )}
        {error !== undefined && <Failure error={error} />}
      </form>
      <TelegramBinding api={api} user={user} onLinked={linked} />
    </>
  );
}
