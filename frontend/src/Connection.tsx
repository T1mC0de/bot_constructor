import { useCallback, useEffect, useState } from "react";
import { ApiError } from "./api.ts";
import { CabinetAPI, botStatuses } from "./cabinet.ts";
import type { Bot, Connection as BotConnection, User } from "./cabinet.ts";
import { TelegramBinding } from "./Account.tsx";
import { Failure, Loading } from "./ui.tsx";
import { useLoad } from "./useLoad.ts";
import { QRCodeSVG } from "qrcode.react";
import { Modal } from "./Modal.tsx";
import { Input } from "./Input.tsx";
import { usernameError } from "./username.ts";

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
  const [username, setUsername] = useState(
    initial.bot.username || pendingUsername(initial.connection),
  );
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  useEffect(() => {
    if (connection?.status !== "pending") return;
    let cancelled = false;
    let timer: number;
    async function poll() {
      try {
        const next = await api.connection(bot.id);
        if (cancelled) return;
        const latest = await api.bot(bot.id);
        if (cancelled) return;
        setBot((current) => ({
          ...latest,
          notify_new_orders: current.notify_new_orders,
        }));
        if (latest.telegram_id) return;
        if (
          next.status === "pending" &&
          Date.parse(next.expires_at) <= Date.now()
        ) {
          const renewed = await api.connect(bot.id, pendingUsername(next));
          if (!cancelled) setConnection(renewed);
        } else setConnection(next);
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
  }, [api, bot.id, connection]);
  async function connect() {
    setBusy(true);
    setError(undefined);
    try {
      setConnection(
        await api.connect(bot.id, username.trim().replace(/^@/, "")),
      );
    } catch (failure) {
      setError(failure);
    } finally {
      setBusy(false);
    }
  }
  async function notifications(enabled: boolean) {
    setBusy(true);
    setError(undefined);
    setNotice("");
    try {
      setBot(await api.updateNotifications(bot.id, enabled));
      setNotice(enabled ? "Уведомления включены" : "Уведомления выключены");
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
  const connected = bot.telegram_id > 0;
  return (
    <>
      <h1>{bot.status === "active" ? "Бот запущен" : "Подключить Telegram"}</h1>
      <p>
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
                  <Input
                    validate={usernameError}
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
                {(connection?.status !== "pending" ||
                  username !== pendingUsername(connection)) && (
                  <button className="primary" type="submit">
                    {busy ? "Подождите…" : "Создать через менеджера"}
                  </button>
                )}
              </fieldset>
            </form>
            {connection?.status === "pending" &&
              username === pendingUsername(connection) && (
                <>
                  <a
                    className="button-link primary-link"
                    href={connection.url}
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    Подтвердить создание в Telegram ↗
                  </a>
                  <p className="hint" role="status">
                    Подтвердите создание в Telegram. Подключение появится здесь
                    автоматически.
                  </p>
                </>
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
      <section className="ui-card connection">
        <h2>Уведомления о заявках</h2>
        <label className="notification-setting">
          <span>
            <strong>Получать новые заявки в Telegram</strong>
            <span className="hint">
              Менеджер пришлёт ответы клиента в ваш личный Telegram.
            </span>
          </span>
          <input
            className="toggle"
            type="checkbox"
            role="switch"
            aria-label="Получать уведомления о новых заявках"
            checked={Boolean(bot.notify_new_orders)}
            disabled={busy || !user.telegram_id}
            onChange={(event) => void notifications(event.target.checked)}
          />
        </label>
        {!user.telegram_id && (
          <p className="hint">
            Подтвердите свой Telegram выше, чтобы включить уведомления.
          </p>
        )}

        {notice && (
          <p role="status" className="notice">
            {notice}
          </p>
        )}
      </section>
      {error !== undefined && <Failure error={error} />}
    </>
  );
}
function Share({ api, id }: { api: CabinetAPI; id: string }) {
  const load = useLoad(useCallback(() => api.share(id), [api, id]));
  const [qr, setQr] = useState(false);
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
            <button aria-label="Показать QR-код" onClick={() => setQr(true)}>
              <svg
                width="22"
                height="22"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                strokeWidth="2"
                aria-hidden="true"
              >
                <path d="M3 3h6v6H3zM15 3h6v6h-6zM3 15h6v6H3zM15 15h3v3h3v3h-6zM12 3v6m-9 3h9v9m3-9h6" />
              </svg>
              QR-код
            </button>
          </div>
        </>
      )}
      {copied && (
        <p className="notice" role="status">
          Ссылка скопирована
        </p>
      )}
      {qr && load.data && (
        <Modal title="qr-title" onClose={() => setQr(false)}>
          <h2 id="qr-title">QR-код вашего бота</h2>
          <p>Покупатель сможет открыть бота, наведя камеру телефона.</p>
          <div className="qr-code">
            <QRCodeSVG
              value={load.data.url}
              size={256}
              marginSize={4}
              title="Ссылка на бота"
            />
          </div>
          <button onClick={() => setQr(false)}>Закрыть</button>
        </Modal>
      )}
      {copyError && (
        <p role="status">Выделите ссылку в поле и скопируйте вручную.</p>
      )}
    </section>
  );
}

function pendingUsername(connection?: BotConnection) {
  if (!connection?.url) return "";
  try {
    return decodeURIComponent(
      new URL(connection.url).pathname.split("/").pop() || "",
    );
  } catch {
    return "";
  }
}
