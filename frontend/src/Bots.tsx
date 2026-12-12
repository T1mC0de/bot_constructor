import { useCallback, useState } from "react";
import { CabinetAPI, botStatuses } from "./cabinet.ts";
import type { Bot } from "./cabinet.ts";
import LegacyDrafts from "./LegacyDrafts.tsx";
import { Failure, Loading } from "./ui.tsx";
import { useLoad } from "./useLoad.ts";

export type Navigate = (path: string) => void;
export function BotList({
  api,
  navigate,
  userId,
}: {
  api: CabinetAPI;
  navigate: Navigate;
  userId: string;
}) {
  const load = useLoad(useCallback(() => api.bots(), [api]));
  const [deleting, setDeleting] = useState<Bot>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  async function remove() {
    if (!deleting) return;
    setBusy(true);
    setError(undefined);
    try {
      await api.deleteBot(deleting.id);
      setDeleting(undefined);
      load.reload();
    } catch (failure) {
      setError(failure);
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <div className="page-heading">
        <div>
          <h1>Мои боты</h1>
          <p>
            Продолжите настройку или откройте бота, который принимает заявки.
          </p>
        </div>
        <button onClick={load.reload} disabled={load.loading}>
          Обновить
        </button>
      </div>
      {load.loading && <Loading />}
      {load.error !== undefined && (
        <Failure error={load.error} retry={load.reload} />
      )}
      {!load.loading && load.data && (
        <div className="draft-list">
          {load.data.items.length === 0 && (
            <div className="ui-card">
              <h2>Создайте первого бота</h2>
              <p>Выберите готовые вопросы для вашего бизнеса.</p>
            </div>
          )}
          {load.data.items.map((bot) => (
            <article className="ui-card bot-card" key={bot.id}>
              <h2>
                {bot.name} <small>{botStatuses[bot.status]}</small>
              </h2>
              {bot.username && <p>@{bot.username}</p>}
              <div className="action-row">
                <button
                  className="primary"
                  onClick={() => navigate("/bots/" + bot.id + "/editor")}
                >
                  {bot.status === "draft"
                    ? "Продолжить настройку"
                    : "Редактировать"}
                </button>
                <button onClick={() => navigate("/bots/" + bot.id + "/orders")}>
                  Заявки
                </button>
                <button
                  onClick={() => navigate("/bots/" + bot.id + "/statistics")}
                >
                  Статистика
                </button>
                <button
                  className="danger-button"
                  onClick={() => {
                    setDeleting(bot);
                    setError(undefined);
                  }}
                >
                  Удалить бота
                </button>
              </div>
            </article>
          ))}
        </div>
      )}
      <button className="primary" onClick={() => navigate("/templates")}>
        + Создать нового бота
      </button>
      <LegacyDrafts api={api} userId={userId} onImported={load.reload} />
      {deleting && (
        <section
          className="ui-card confirm-panel"
          role="dialog"
          aria-modal="false"
          aria-labelledby="delete-title"
        >
          <h2 id="delete-title">Удалить «{deleting.name}»?</h2>
          <p>
            Анкета, заявки и статистика будут удалены из сервиса.
            Telegram-аккаунт бота останется у вас.
          </p>
          <div className="action-row">
            <button
              disabled={busy}
              className="danger-button"
              onClick={() => void remove()}
            >
              {busy ? "Удаление…" : "Удалить навсегда"}
            </button>
            <button disabled={busy} onClick={() => setDeleting(undefined)}>
              Отмена
            </button>
          </div>
          {error !== undefined && <Failure error={error} />}
        </section>
      )}
    </>
  );
}
export function Templates({
  api,
  navigate,
  goal,
}: {
  api: CabinetAPI;
  navigate: Navigate;
  goal?: string;
}) {
  const load = useLoad(useCallback(() => api.templates(), [api]));
  const [selected, setSelected] = useState(goal || "orders");
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  async function create() {
    setBusy(true);
    setError(undefined);
    try {
      const template = load.data?.items.find((item) => item.id === selected);
      if (!template) return;
      const bot = await api.createBot(name.trim() || template.name, selected);
      sessionStorage.removeItem("botconstructor-goal");
      navigate("/bots/" + bot.id + "/editor");
    } catch (failure) {
      setError(failure);
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <h1>Выберите задачу бота</h1>
      <p>В шаблоне уже есть приветствие и вопросы. Их можно изменить.</p>
      {load.loading && <Loading />}
      {load.error !== undefined && (
        <Failure error={load.error} retry={load.reload} />
      )}
      {load.data && !load.loading && (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            void create();
          }}
          className="screen-form"
        >
          <fieldset disabled={busy}>
            <div className="template-grid">
              {load.data.items.map((template) => (
                <button
                  key={template.id}
                  type="button"
                  className="template-choice ui-card"
                  aria-pressed={selected === template.id}
                  onClick={() => setSelected(template.id)}
                >
                  <strong>{template.name}</strong>
                  <span>
                    {template.survey.questions
                      .map((question) => question.text)
                      .join(" · ")}
                  </span>
                </button>
              ))}
            </div>
            <label className="field">
              Название бота
              <input
                value={name}
                onChange={(event) => setName(event.target.value)}
                maxLength={64}
                placeholder="Например, Цветы у дома"
              />
            </label>
            <button
              className="primary"
              type="submit"
              disabled={!load.data.items.some((item) => item.id === selected)}
            >
              {busy ? "Создаём…" : "Настроить вопросы →"}
            </button>
          </fieldset>
        </form>
      )}
      {error !== undefined && <Failure error={error} />}
    </>
  );
}

export function BotHeading({ api, id }: { api: CabinetAPI; id: string }) {
  const load = useLoad(useCallback(() => api.bot(id), [api, id]));
  return load.data ? <p className="bot-context">{load.data.name}</p> : null;
}
