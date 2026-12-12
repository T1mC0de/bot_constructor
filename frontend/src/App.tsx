import { useState } from "react";
import OrdersList from "./OrdersList.tsx";
import SurveyEditor from "./SurveyEditor.tsx";
import { saveSurvey, errorMessage } from "./api.ts";
import type { Survey } from "./api.ts";
import "./redesign.css";

interface Draft {
  id: string;
  name: string;
  survey: Survey;
  admin: string;
  username: string;
}
const templates = [
  {
    title: "Принимать заказы",
    questions: [
      "Что хотите заказать?",
      "На какую дату?",
      "Как с вами связаться?",
    ],
  },
  {
    title: "Записывать клиентов",
    questions: [
      "На какую услугу?",
      "В какой день удобно?",
      "Как с вами связаться?",
    ],
  },
  {
    title: "Собирать заявки",
    questions: [
      "Чем можем помочь?",
      "Расскажите подробнее",
      "Как с вами связаться?",
    ],
  },
];
const key = "botconstructor-drafts-v1";
function readDrafts(): Draft[] {
  try {
    const value: unknown = JSON.parse(localStorage.getItem(key) || "[]");
    if (!Array.isArray(value)) return [];
    return value.filter(
      (item): item is Draft =>
        item &&
        typeof item.id === "string" &&
        typeof item.name === "string" &&
        typeof item.admin === "string" &&
        typeof item.username === "string" &&
        typeof item.survey?.greeting === "string" &&
        Array.isArray(item.survey.questions) &&
        item.survey.questions.every(
          (q: { id?: unknown; text?: unknown }) =>
            typeof q.id === "string" && typeof q.text === "string",
        ),
    );
  } catch {
    return [];
  }
}

export default function App() {
  const [page, setPage] = useState("landing");
  const [drafts, setDrafts] = useState(readDrafts);
  const [selected, setSelected] = useState("");
  const [notice, setNotice] = useState("");
  const [saving, setSaving] = useState(false);
  const current = drafts.find((draft) => draft.id === selected);
  function persist(next: Draft[]) {
    try {
      localStorage.setItem(key, JSON.stringify(next));
      setDrafts(next);
      setNotice("Черновик сохранён в этом браузере");
    } catch {
      setNotice("Не удалось сохранить черновик. Освободите место в браузере.");
    }
  }
  function update(patch: Partial<Draft>) {
    persist(
      drafts.map((draft) =>
        draft.id === selected ? { ...draft, ...patch } : draft,
      ),
    );
  }
  function create(index: number) {
    const draft: Draft = {
      id: crypto.randomUUID(),
      name: templates[index].title,
      admin: "",
      username: "",
      survey: {
        greeting: "Здравствуйте! Помогу оставить заявку.",
        questions: templates[index].questions.map((text) => ({
          id: crypto.randomUUID().replaceAll("-", ""),
          text,
        })),
      },
    };
    persist([...drafts, draft]);
    setSelected(draft.id);
    setPage("editor");
  }
  async function activate() {
    if (!current) return;
    setSaving(true);
    try {
      await saveSurvey(current.survey);
      setNotice(
        "Вопросы сохранены на сервере для подключённого бота. Запуск нового Telegram-бота ожидает подключения менеджера.",
      );
    } catch (error) {
      setNotice(errorMessage(error));
    } finally {
      setSaving(false);
    }
  }
  const goals = (
    <div className="goal-list">
      {templates.map((template, index) => (
        <button key={template.title} onClick={() => create(index)}>
          {template.title}
          <span aria-hidden="true">→</span>
        </button>
      ))}
    </div>
  );
  return (
    <div className="product">
      <header className="product-header">
        <button className="wordmark" onClick={() => setPage("landing")}>
          Ботконструктор
        </button>
        <button onClick={() => setPage("home")}>Мои боты</button>
      </header>
      {page === "landing" ? (
        <main className="landing">
          <section className="hero">
            <div>
              <div className="red-line" />
              <h1>
                Ваш бот
                <br />
                принимает заявки
              </h1>
              <p>
                Создайте Telegram-бота для своего бизнеса. Он задаст нужные
                вопросы и соберёт ответы в одном месте.
              </p>
              <button className="primary" onClick={() => setPage("templates")}>
                Создать бота →
              </button>
            </div>
            <div className="goal-panel">
              <h2>Выберите цель</h2>
              {goals}
            </div>
          </section>
          <section className="steps">
            <h2>От идеи до первой заявки</h2>
            <div className="step-grid">
              {["Выберите вопросы", "Настройте ответы", "Поделитесь ботом"].map(
                (text, index) => (
                  <article className="ui-card" key={text}>
                    <span>{index + 1}</span>
                    <h3>{text}</h3>
                  </article>
                ),
              )}
            </div>
          </section>
          <section className="faq">
            <h2>Что понадобится</h2>
            <details>
              <summary>Нужно ли уметь программировать?</summary>
              <p>
                Выберите вопросы и при необходимости добавьте кнопки ответа.
                Программирование, настройку в Telegram и хранение на сервере мы
                берём на себя.
              </p>
            </details>
            <details>
              <summary>Где покупатели найдут бота?</summary>
              <p>
                В Telegram по выбранному вами никнейму бота. Ссылку можно
                разместить на сайте и в профиле бизнеса.
              </p>
            </details>
            <details>
              <summary>Как долго будет делаться бот?</summary>
              <p>
                Сценарий готов моментально после выбора вопросов. Для запуска в
                Telegram потребуется подтвердить создание бота через менеджера.
              </p>
            </details>
          </section>
        </main>
      ) : (
        <div className="workspace">
          <nav className="sidebar" aria-label="Кабинет">
            <button onClick={() => setPage("home")}>Мои боты</button>
            {current && (
              <button onClick={() => setPage("editor")}>Редактор</button>
            )}
            <button onClick={() => setPage("orders")}>Заявки</button>
          </nav>
          <main className="workspace-main">
            {page === "home" && (
              <>
                <h1>Мои боты</h1>
                <p>Продолжите настройку или создайте нового бота.</p>
                <div className="draft-list">
                  {drafts.map((draft) => (
                    <article className="ui-card" key={draft.id}>
                      <h2>
                        {draft.name} <small>Черновик</small>
                      </h2>
                      <p>Сохранён в этом браузере</p>
                      <button
                        onClick={() => {
                          setSelected(draft.id);
                          setPage("editor");
                        }}
                      >
                        Продолжить настройку
                      </button>
                    </article>
                  ))}
                </div>
                <button
                  className="primary"
                  onClick={() => setPage("templates")}
                >
                  + Создать нового бота
                </button>
              </>
            )}
            {page === "templates" && (
              <>
                <h1>Выберите задачу бота</h1>
                <p>Готовые вопросы можно изменить под свой бизнес.</p>
                {goals}
              </>
            )}
            {page === "editor" && current && (
              <>
                <h1>Что бот спросит у клиента</h1>
                <label className="field">
                  Название бота
                  <input
                    value={current.name}
                    maxLength={60}
                    onChange={(event) => update({ name: event.target.value })}
                  />
                </label>
                <SurveyEditor
                  key={current.id}
                  initial={current.survey}
                  onSave={(survey) => update({ survey })}
                />
                <button className="primary" onClick={() => setPage("launch")}>
                  Дальше · подключить Telegram
                </button>
              </>
            )}
            {page === "launch" && current && (
              <>
                <h1>Подключить Telegram</h1>
                <p>
                  Создание через менеджера ботов позволяет обойтись без
                  BotFather. Владелец подтверждает создание в Telegram.
                </p>
                <div className="ui-card connection">
                  <label className="field">
                    Ваш никнейм администратора в Telegram
                    <input
                      value={current.admin}
                      placeholder="@yourname"
                      onChange={(event) =>
                        update({ admin: event.target.value })
                      }
                    />
                  </label>
                  <label className="field">
                    Желаемый никнейм бота
                    <input
                      value={current.username}
                      placeholder="flowers_shop_bot"
                      onChange={(event) =>
                        update({ username: event.target.value })
                      }
                    />
                  </label>
                  <p className="hint">
                    Менеджер ещё не подключён к сервису. Эти данные сохраняются
                    в черновике. Доступность никнейма подтвердит Telegram.
                  </p>
                  <button disabled={saving} onClick={() => void activate()}>
                    Сохранить вопросы на сервере
                  </button>
                  <p className="hint">
                    Текущий сервер обслуживает одну активную анкету. Сохранение
                    заменит вопросы подключённого бота.
                  </p>
                </div>
              </>
            )}
            {page === "orders" && (
              <>
                <h1>Заявки</h1>
                <OrdersList />
              </>
            )}
            {notice && (
              <p role="status" className="notice">
                {notice}
              </p>
            )}
          </main>
        </div>
      )}
    </div>
  );
}
