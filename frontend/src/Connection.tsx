import { useCallback, useEffect, useState } from "react";
import { ApiError } from "./api.ts";
import { CabinetAPI, botStatuses } from "./cabinet.ts";
import type { Bot, Connection as BotConnection, User } from "./cabinet.ts";
import { TelegramBinding } from "./Account.tsx";
import { Failure, Loading } from "./ui.tsx";
import { useLoad } from "./useLoad.ts";
import { formatReceivedAt as formatDate } from "./format.ts";

export default function Connection({
  api,
  id,
}: {
  api: CabinetAPI;
  id: string;
}) {
  const load = useLoad(
    useCallback(async () => {
      const [bot, user] = await Promise.all([api.bot(id), api.profile()]);
      let connection: BotConnection | undefined;
      try {
        connection = await api.connection(id);
      } catch (error) {
        if (!(error instanceof ApiError && error.status === 404)) throw error;
      }
      return { bot, user, connection };
    }, [api, id]),
  );
  if (load.loading) return <Loading />;
  if (load.error !== undefined)
    return <Failure error={load.error} retry={load.reload} />;
  return load.data ? <ConnectionForm api={api} initial={load.data} /> : null;
}
function ConnectionForm({
  api,
  initial,
}: {
  api: CabinetAPI;
  initial: { bot: Bot; user: User; connection?: BotConnection };
}) {
  const [bot, setBot] = useState(initial.bot);
  const [user, setUser] = useState(initial.user);
  const [connection, setConnection] = useState(initial.connection);
  const [username, setUsername] = useState(initial.bot.username || "");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  const [now, setNow] = useState(() => Date.now());
  const expired =
    connection?.status === "pending" &&
    Date.parse(connection.expires_at) <= now;
  useEffect(() => {
    if (
      connection?.status !== "pending" ||
      Date.parse(connection.expires_at) <= Date.now()
    )
      return;
    let cancelled = false;
    let timer: number;
    async function poll() {
      setNow(Date.now());
      if (!connection || Date.parse(connection.expires_at) <= Date.now())
        return;
      try {
        const [next, latest] = await Promise.all([
          api.connection(bot.id),
          api.bot(bot.id),
        ]);
        if (!cancelled) {
          setConnection(next);
          setBot(latest);
          setError(undefined);
        }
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
  }, [api, bot.id, connection]);
  async function connect() {
    setBusy(true);
    setError(undefined);
    try {
      setConnection(
        await api.connect(bot.id, username.trim().replace(/^@/, "")),
      );
      setNow(Date.now());
    } catch (failure) {
      setError(failure);
    } finally {
      setBusy(false);
    }
  }
  async function lifecycle(action: "publish" | "pause") {
    setBusy(true);
    setError(undefined);
    try {
      setBot(await api[action](bot.id));
    } catch (failure) {
      setError(failure);
    } finally {
      setBusy(false);
    }
  }
  async function refresh() {
    setBusy(true);
    setError(undefined);
    try {
      setConnection(await api.connection(bot.id));
      setBot(await api.bot(bot.id));
      setNow(Date.now());
    } catch (failure) {
      setError(failure);
    } finally {
      setBusy(false);
    }
  }
  const connected = bot.telegram_id > 0;
  return (
    <>
      <h1>{bot.status === "active" ? "Бот запущен" : "Подключить Telegram"}</h1>
      <p>
        {bot.name} ·{" "}
        <span className="status-pill">{botStatuses[bot.status]}</span>
      </p>
      {!connected && (
        <>
          <TelegramBinding api={api} user={user} onLinked={setUser} />
          <section className="ui-card connection">
            <h2>Создайте своего бота</h2>
            <p>
              Выберите никнейм и подтвердите создание в Telegram через нашего
              менеджера.
            </p>
            <form
              className="screen-form"
              onSubmit={(event) => {
                event.preventDefault();
                void connect();
              }}
            >
              <fieldset disabled={busy || !user.telegram_id}>
                <label className="field">
                  Никнейм нового бота
                  <input
                    value={username}
                    required
                    minLength={5}
                    maxLength={32}
                    pattern="[A-Za-z][A-Za-z0-9_]{1,28}[Bb][Oo][Tt]"
                    placeholder="flowers_shop_bot"
                    onChange={(event) => setUsername(event.target.value)}
                  />
                </label>
                <p className="hint">
                  Латинские буквы, цифры и подчёркивания, от 5 до 32 символов,
                  окончание bot. Доступность проверит Telegram.
                </p>
                <button
                  className="primary"
                  type="submit"
                  disabled={connection?.status === "pending" && !expired}
                >
                  {busy
                    ? "Подождите…"
                    : expired
                      ? "Получить новую ссылку создания"
                      : "Создать через менеджера"}
                </button>
              </fieldset>
            </form>
            {connection?.status === "pending" && !expired && (
              <>
                <a
                  className="button-link primary-link"
                  href={connection.url}
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  Подтвердить создание в Telegram ↗
                </a>
                <p role="status">
                  Ожидаем подтверждение. Ссылка действует до{" "}
                  {formatDate(connection.expires_at)}.
                </p>
                <button disabled={busy} onClick={() => void refresh()}>
                  Проверить подключение
                </button>
              </>
            )}
            {expired && (
              <p role="status">Срок ожидания истёк. Получите новую ссылку.</p>
            )}
          </section>
        </>
      )}
      {connected && (
        <section className="ui-card connection">
          <h2>@{bot.username}</h2>
          <p>
            Telegram подключён. Можно опубликовать вопросы и поделиться ссылкой.
          </p>
          <div className="action-row">
            {bot.status === "active" ? (
              <button disabled={busy} onClick={() => void lifecycle("pause")}>
                Поставить на паузу
              </button>
            ) : (
              <button
                disabled={busy}
                className="primary"
                onClick={() => void lifecycle("publish")}
              >
                {busy ? "Подождите…" : "Запустить бота"}
              </button>
            )}
          </div>
        </section>
      )}
      {bot.status === "active" && <Share api={api} id={bot.id} />}
      {error !== undefined && <Failure error={error} />}
    </>
  );
}
function Share({ api, id }: { api: CabinetAPI; id: string }) {
  const load = useLoad(useCallback(() => api.share(id), [api, id]));
  const [copied, setCopied] = useState(false);
  const [copyError, setCopyError] = useState(false);
  async function copy() {
    try {
      await navigator.clipboard.writeText(load.data!.url);
      setCopied(true);
      setCopyError(false);
    } catch {
      setCopyError(true);
    }
  }
  return (
    <section className="ui-card connection">
      <h2>Ссылка для клиентов</h2>
      {load.loading && <Loading />}
      {load.error !== undefined && (
        <Failure error={load.error} retry={load.reload} />
      )}
      {load.data && (
        <>
          <label className="field">
            Ссылка на бота
            <input
              value={load.data.url}
              readOnly
              onFocus={(event) => event.target.select()}
            />
          </label>
          <div className="action-row">
            <button onClick={() => void copy()}>Скопировать ссылку</button>
            <a href={load.data.url} target="_blank" rel="noopener noreferrer">
              Открыть бота ↗
            </a>
          </div>
        </>
      )}
      {copied && <p role="status">Ссылка скопирована</p>}
      {copyError && (
        <p role="status">Выделите ссылку в поле и скопируйте вручную.</p>
      )}
    </section>
  );
}
