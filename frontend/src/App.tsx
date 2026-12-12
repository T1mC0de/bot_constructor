import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { CabinetAPI } from "./cabinet.ts";
import type { Session, User } from "./cabinet.ts";
import Login from "./Login.tsx";
import { BotList, Templates, BotHeading } from "./Bots.tsx";
import BotEditor from "./BotEditor.tsx";
import Connection from "./Connection.tsx";
import Applications from "./Applications.tsx";
import Statistics, { AccountStatistics } from "./Statistics.tsx";
import Account from "./Account.tsx";
import { Failure, Loading } from "./ui.tsx";

const sessionKey = "botconstructor-session-v2";
function readToken() {
  try {
    return sessionStorage.getItem(sessionKey) || "";
  } catch {
    return "";
  }
}
function rememberToken(token: string) {
  try {
    if (token) sessionStorage.setItem(sessionKey, token);
    else sessionStorage.removeItem(sessionKey);
  } catch {
    /* The current session also stays in memory. */
  }
}
function savedGoal() {
  return sessionStorage.getItem("botconstructor-goal") || "";
}

export default function App() {
  const [route, setRoute] = useState(window.location.hash.slice(1) || "/");
  const [token, setToken] = useState(readToken);
  const [user, setUser] = useState<User>();
  const [initializing, setInitializing] = useState(Boolean(token));
  const [error, setError] = useState<unknown>();
  const [attempt, setAttempt] = useState(0);
  const [message, setMessage] = useState("");
  const dirty = useRef(false);
  const api = useMemo(() => new CabinetAPI(token), [token]);
  const onDirty = useCallback((value: boolean) => {
    dirty.current = value;
  }, []);
  const navigate = useCallback((path: string) => {
    if (path === (window.location.hash.slice(1) || "/")) return;
    if (
      dirty.current &&
      !window.confirm("Есть несохранённые изменения. Покинуть редактор?")
    )
      return;
    dirty.current = false;
    window.location.hash = path;
  }, []);
  useEffect(() => {
    let previous = window.location.hash.slice(1) || "/";
    const change = () => {
      const next = window.location.hash.slice(1) || "/";
      if (
        dirty.current &&
        !window.confirm("Есть несохранённые изменения. Покинуть редактор?")
      ) {
        window.history.replaceState(null, "", "#" + previous);
        return;
      }
      dirty.current = false;
      previous = next;
      setRoute(next);
    };
    const unload = (event: BeforeUnloadEvent) => {
      if (dirty.current) {
        event.preventDefault();
        event.returnValue = "";
      }
    };
    window.addEventListener("hashchange", change);
    window.addEventListener("beforeunload", unload);
    return () => {
      window.removeEventListener("hashchange", change);
      window.removeEventListener("beforeunload", unload);
    };
  }, []);
  useEffect(() => {
    const expired = (event: Event) => {
      if ((event as CustomEvent<string>).detail !== token) return;
      const requested = window.location.hash.slice(1);
      if (/^\/(bots|account)(\/|$)/.test(requested))
        sessionStorage.setItem("botconstructor-return-to", requested);
      rememberToken("");
      setToken("");
      setUser(undefined);
      dirty.current = false;
      setInitializing(false);
      setMessage("Сессия истекла. Войдите снова.");
      window.location.hash = "/login";
    };
    window.addEventListener("cabinet-session-expired", expired);
    return () => window.removeEventListener("cabinet-session-expired", expired);
  }, [token]);
  useEffect(() => {
    let ignore = false;
    if (!token) return;
    api.profile().then(
      (profile) => {
        if (!ignore) {
          setUser(profile);
          setInitializing(false);
        }
      },
      (failure) => {
        if (!ignore) {
          setError(failure);
          setInitializing(false);
        }
      },
    );
    return () => {
      ignore = true;
    };
  }, [api, token, attempt]);
  function begin(goal = "") {
    sessionStorage.removeItem("botconstructor-return-to");
    if (goal) sessionStorage.setItem("botconstructor-goal", goal);
    else sessionStorage.removeItem("botconstructor-goal");
    navigate(
      token && user ? "/templates" + (goal ? "/" + goal : "") : "/register",
    );
  }
  function login(session: Session) {
    setInitializing(true);
    setError(undefined);
    rememberToken(session.access_token);
    setToken(session.access_token);
    setUser(session.user);
    setMessage("");
    const goal = savedGoal();
    const requested = /^\/(bots|account)(\/|$)/.test(route)
      ? route
      : sessionStorage.getItem("botconstructor-return-to") || "";
    sessionStorage.removeItem("botconstructor-return-to");
    navigate(requested || (goal ? "/templates/" + goal : "/bots"));
  }
  async function logout() {
    await api.logout();
    rememberToken("");
    setToken("");
    setUser(undefined);
    navigate("/");
  }
  const parts = route.split("/").filter(Boolean);
  const page = parts[0] || "landing";
  const id = parts[1] || "";
  const section = parts[2] || "editor";
  const inBot = page === "bots" && Boolean(id);
  let screen;
  if (page === "landing") screen = <Landing begin={begin} />;
  else if (!token || page === "login" || page === "register")
    screen = (
      <Login
        key={page}
        onLogin={login}
        message={message}
        register={page === "register"}
      />
    );
  else if (initializing)
    screen = (
      <main className="workspace-main">
        <Loading />
      </main>
    );
  else if (error !== undefined)
    screen = (
      <main className="workspace-main">
        <Failure
          error={error}
          retry={() => {
            setInitializing(true);
            setError(undefined);
            setAttempt((value) => value + 1);
          }}
        />
      </main>
    );
  else
    screen = (
      <div className="workspace">
        <nav className="sidebar" aria-label="Кабинет">
          <button
            aria-current={page === "bots" && !inBot ? "page" : undefined}
            onClick={() => navigate("/bots")}
          >
            Мои боты
          </button>
          {inBot && (
            <div className="bot-subnav" aria-label="Разделы выбранного бота">
              {[
                ["editor", "Редактор"],
                ["connection", "Настройки"],
                ["orders", "Заявки"],
                ["statistics", "Статистика"],
              ].map(([path, label]) => (
                <button
                  key={path}
                  aria-current={section === path ? "page" : undefined}
                  onClick={() =>
                    navigate(
                      path === "statistics"
                        ? "/account/statistics/" + id
                        : "/bots/" + id + "/" + path,
                    )
                  }
                >
                  {label}
                </button>
              ))}
            </div>
          )}
          <button
            aria-current={page === "account" ? "page" : undefined}
            onClick={() => navigate("/account")}
          >
            Аккаунт
          </button>
          {page === "account" && (
            <div className="bot-subnav">
              <button
                aria-current={id === "statistics" ? "page" : undefined}
                onClick={() => navigate("/account/statistics")}
              >
                Статистика
              </button>
            </div>
          )}
        </nav>
        <main className="workspace-main" key={token + route}>
          {inBot && section !== "editor" && <BotHeading api={api} id={id} />}
          {page === "bots" && !inBot && (
            <BotList api={api} navigate={navigate} userId={user!.id} />
          )}
          {page === "templates" && (
            <Templates api={api} navigate={navigate} goal={id || savedGoal()} />
          )}
          {page === "account" &&
            (id === "statistics" ? (
              <AccountStatistics
                api={api}
                selected={parts[2] || ""}
                navigate={navigate}
              />
            ) : (
              <>
                <Account api={api} onUser={setUser} onLogout={logout} />
                <section className="ui-card">
                  <h2>Статистика ваших ботов</h2>
                  <p>
                    Диалоги, заявки и конверсия — по всем ботам или по
                    выбранному.
                  </p>
                  <button onClick={() => navigate("/account/statistics")}>
                    Посмотреть статистику
                  </button>
                </section>
              </>
            ))}
          {inBot && section === "editor" && (
            <BotEditor
              api={api}
              id={id}
              navigate={navigate}
              onDirty={onDirty}
            />
          )}
          {inBot && section === "connection" && (
            <Connection api={api} id={id} />
          )}
          {inBot && section === "orders" && (
            <Applications
              api={api}
              id={id}
              orderId={parts[3]}
              navigate={navigate}
            />
          )}
          {inBot && section === "statistics" && (
            <Statistics api={api} id={id} />
          )}
          {(!["bots", "templates", "account"].includes(page) ||
            (inBot &&
              !["editor", "connection", "orders", "statistics"].includes(
                section,
              ))) && (
            <>
              <h1>Страница не найдена</h1>
              <button onClick={() => navigate("/bots")}>К моим ботам</button>
            </>
          )}
        </main>
      </div>
    );
  return (
    <div className="product">
      <header className="product-header">
        <button className="wordmark" onClick={() => navigate("/")}>
          <img src="/logo.svg" width="34" height="34" alt="" />
          Ботконструктор
        </button>
        <div className="action-row">
          <button onClick={() => navigate(token ? "/bots" : "/login")}>
            {token ? "Мои боты" : "Войти"}
          </button>
          {user && token && (
            <button onClick={() => navigate("/account")}>
              {user.name || "Аккаунт"}
            </button>
          )}
        </div>
      </header>
      {screen}
    </div>
  );
}

function Landing({ begin }: { begin: (goal?: string) => void }) {
  return (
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
            Создайте Telegram-бота для своего бизнеса. Он задаст нужные вопросы
            и соберёт ответы в одном месте.
          </p>
          <button className="primary" onClick={() => begin()}>
            Создать бота →
          </button>
        </div>
        <div className="goal-panel">
          <h2>Выберите цель</h2>
          <div className="goal-list">
            {[
              ["orders", "Принимать заказы"],
              ["booking", "Записывать клиентов"],
              ["leads", "Собирать заявки"],
            ].map(([goal, label]) => (
              <button key={goal} onClick={() => begin(goal)}>
                {label}
                <span aria-hidden="true">→</span>
              </button>
            ))}
          </div>
        </div>
      </section>
      <section className="steps">
        <h2>От идеи до первой заявки</h2>
        <div className="step-grid">
          {[
            "Выберите вопросы",
            "Подтвердите бота в Telegram",
            "Поделитесь ссылкой",
          ].map((label, index) => (
            <article className="ui-card" key={label}>
              <span>{index + 1}</span>
              <h3>{label}</h3>
            </article>
          ))}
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
            В Telegram по выбранному вами никнейму. Ссылку можно разместить на
            сайте и в профиле бизнеса.
          </p>
        </details>
        <details>
          <summary>Как долго будет делаться бот?</summary>
          <p>
            Сценарий готов моментально после выбора вопросов. Подтвердите
            создание в Telegram и нажмите «Запустить бота».
          </p>
        </details>
      </section>
    </main>
  );
}
