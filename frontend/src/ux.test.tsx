import { render, screen, within, waitFor, act } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import { Input } from "./Input.tsx";
import { usernameError } from "./username.ts";
import { BotList } from "./Bots.tsx";
import LegacyDrafts from "./LegacyDrafts.tsx";
import Connection from "./Connection.tsx";
import { TelegramBinding } from "./Account.tsx";
import Login from "./Login.tsx";
import { AccountStatistics } from "./Statistics.tsx";
import { CabinetAPI } from "./cabinet.ts";

const api = new CabinetAPI("test");
const bot = {
  id: "one",
  name: "Цветы",
  status: "draft",
  username: "",
  telegram_id: 0,
  revision: 1,
  created_at: "2026-12-12T00:00:00Z",
};
const profile = {
  id: "owner",
  name: "Анна",
  email: "anna@example.test",
  telegram_id: 0,
};
function json(value: unknown, status = 200) {
  return new Response(JSON.stringify(value), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  localStorage.clear();
});

test("username error explains bot suffix and clears after correction", async () => {
  const save = vi.fn();
  const user = userEvent.setup();
  render(
    <form
      onSubmit={(event) => {
        event.preventDefault();
        save();
      }}
    >
      <label>
        Никнейм
        <Input
          required
          pattern="[A-Za-z][A-Za-z0-9_]{1,28}[Bb][Oo][Tt]"
          validate={usernameError}
        />
      </label>
      <button>Продолжить</button>
    </form>,
  );
  await user.type(screen.getByLabelText(/^Никнейм/), "flowers");
  await user.click(screen.getByRole("button"));
  expect(screen.getByRole("alert")).toHaveTextContent("Добавьте bot в конце");
  expect(save).not.toHaveBeenCalled();
  await user.type(screen.getByLabelText(/^Никнейм/), "_bot");
  await user.click(screen.getByRole("button"));
  expect(save).toHaveBeenCalledOnce();
  expect(screen.queryByRole("alert")).not.toBeInTheDocument();
});

test("bot deletion opens a visible modal and removes only after successful DELETE", async () => {
  let deleted = false;
  const fetcher = vi.fn(async (_path: unknown, init?: RequestInit) => {
    if (init?.method === "DELETE") {
      deleted = true;
      return new Response(null, { status: 204 });
    }
    return json({ items: deleted ? [] : [bot] });
  });
  vi.stubGlobal("fetch", fetcher);
  const user = userEvent.setup();
  render(<BotList api={api} navigate={vi.fn()} userId="owner" />);
  await user.click(await screen.findByRole("button", { name: "Удалить бота" }));
  const modal = screen.getByRole("dialog");
  expect(modal).toHaveAttribute("aria-modal", "true");
  expect(deleted).toBe(false);
  await user.click(
    within(modal).getByRole("button", { name: "Удалить навсегда" }),
  );
  await screen.findByText("Создайте первого бота");
  expect(deleted).toBe(true);
  expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
});

test("old drafts can be deleted without importing them", async () => {
  localStorage.setItem(
    "botconstructor-drafts-v1",
    JSON.stringify([
      {
        id: "old",
        name: "Черновик",
        survey: {
          greeting: "Привет",
          questions: [{ id: "q", text: "Заказ?" }],
        },
      },
    ]),
  );
  const user = userEvent.setup();
  render(<LegacyDrafts api={api} userId="owner" onImported={vi.fn()} />);
  expect(screen.queryByText("Скачать вопросы")).not.toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Удалить черновик" }));
  await user.click(
    within(screen.getByRole("dialog")).getByRole("button", {
      name: "Удалить навсегда",
    }),
  );
  expect(JSON.parse(localStorage.getItem("botconstructor-drafts-v1")!)).toEqual(
    [],
  );
});

test("registration sends the chosen name with a distinct intent", async () => {
  const fetcher = vi.fn(async (path: unknown, _init?: RequestInit) =>
    String(path).endsWith("challenges")
      ? json({ challenge_id: "c", expires_at: "2099-01-01T00:00:00Z" }, 202)
      : json(
          {
            access_token: "s",
            user: profile,
            expires_at: "2099-01-01T00:00:00Z",
          },
          201,
        ),
  );
  vi.stubGlobal("fetch", fetcher);
  const login = vi.fn();
  const user = userEvent.setup();
  render(<Login register onLogin={login} message="" />);
  await user.type(screen.getByLabelText("Ваше имя"), "Анна");
  await user.type(
    screen.getByLabelText("Электронная почта"),
    "anna@example.test",
  );
  await user.click(screen.getByRole("button", { name: "Получить код" }));
  await user.type(await screen.findByLabelText("Код из письма"), "123456");
  await user.click(screen.getByRole("button", { name: "Подтвердить и войти" }));
  const challengeCall = fetcher.mock.calls.find(([path]) =>
    String(path).endsWith("challenges"),
  );
  expect(JSON.parse(challengeCall![1]!.body as string)).toMatchObject({
    name: "Анна",
  });
  const call = fetcher.mock.calls.find(([path]) =>
    String(path).endsWith("sessions"),
  );
  expect(JSON.parse(call![1]!.body as string)).toMatchObject({
    intent: "register",
    name: "Анна",
  });
  expect(login).toHaveBeenCalledOnce();
});

test("share dialog contains a locally generated QR code", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: unknown) => {
      const url = String(path);
      if (url.endsWith("/me")) return json(profile);
      if (url.endsWith("/share"))
        return json({ url: "https://t.me/flowers_bot" });
      if (url.endsWith("/connection"))
        return json({
          status: "connected",
          url: "https://t.me/flowers_bot",
          expires_at: "2099-01-01T00:00:00Z",
        });
      return json({
        ...bot,
        status: "active",
        telegram_id: 123,
        username: "flowers_bot",
      });
    }),
  );
  const user = userEvent.setup();
  render(<Connection api={api} id="one" />);
  await user.click(
    await screen.findByRole("button", { name: "Показать QR-код" }),
  );
  expect(
    within(screen.getByRole("dialog")).getByText("QR-код вашего бота"),
  ).toBeInTheDocument();
  expect(screen.getByRole("dialog").querySelector("svg path")).not.toBeNull();
  await user.click(screen.getByRole("button", { name: "Закрыть" }));
  expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
});

test("Telegram binding renews an expired link automatically", async () => {
  let links = 0;
  const fetcher = vi.fn(async (path: unknown) =>
    String(path).endsWith("telegram-link")
      ? json(
          {
            url: "https://t.me/manager?start=" + ++links,
            expires_at: new Date(Date.now() + 1000).toISOString(),
          },
          201,
        )
      : json(profile),
  );
  vi.stubGlobal("fetch", fetcher);
  const user = userEvent.setup();
  const view = render(
    <TelegramBinding api={api} user={profile} onLinked={vi.fn()} />,
  );
  await user.click(
    screen.getByRole("button", { name: "Подтвердить Telegram" }),
  );
  await screen.findByRole("link", { name: /Открыть менеджера/ });
  vi.useFakeTimers();
  view.rerender(
    <TelegramBinding api={api} user={profile} onLinked={vi.fn()} />,
  );
  await act(async () => {
    await vi.advanceTimersByTimeAsync(3100);
  });
  expect(links).toBe(2);
  expect(screen.getByRole("link")).toHaveAttribute(
    "href",
    "https://t.me/manager?start=2",
  );
  expect(
    screen.queryByRole("button", { name: /Я нажал|новую ссылку/ }),
  ).not.toBeInTheDocument();
});

test("account statistics aggregates bots and preserves a selected bot filter", async () => {
  const stats = {
    started: 4,
    answered: 2,
    submitted: 1,
    conversion: 0.25,
    by_status: { new: 1, in_progress: 0, done: 0 },
    by_day: [{ date: "2026-12-12", started: 4, answered: 2, submitted: 1 }],
  };
  const fetcher = vi.fn(async (path: unknown) =>
    String(path).endsWith("/bots")
      ? json({ items: [bot, { ...bot, id: "two", name: "Пекарня" }] })
      : json(stats),
  );
  vi.stubGlobal("fetch", fetcher);
  const navigate = vi.fn();
  const user = userEvent.setup();
  const view = render(
    <AccountStatistics api={api} selected="" navigate={navigate} />,
  );
  await screen.findByText(/Конверсия/);
  expect(screen.getByText(/Конверсия/)).toHaveTextContent("25");
  expect(screen.getByText("Начали диалог").parentElement).toHaveTextContent(
    "8",
  );
  await user.selectOptions(screen.getByLabelText("Бот"), "two");
  expect(navigate).toHaveBeenCalledWith("/account/statistics/two");
  view.rerender(
    <AccountStatistics api={api} selected="two" navigate={navigate} />,
  );
  await waitFor(() =>
    expect(screen.getByText("Начали диалог").parentElement).toHaveTextContent(
      "4",
    ),
  );
  expect(screen.getByLabelText("Бот")).toHaveValue("two");
});

test("pending bot creation renews automatically using the saved nickname", async () => {
  vi.useFakeTimers();
  let pending = {
    status: "pending",
    url: "https://t.me/newbot/manager/flowers_bot?name=Flowers",
    expires_at: new Date(Date.now() - 1000).toISOString(),
  };
  const fetcher = vi.fn(async (path: unknown, init?: RequestInit) => {
    if (String(path).endsWith("/me"))
      return json({ ...profile, telegram_id: 123 });
    if (String(path).endsWith("/connection")) {
      if (init?.method === "POST") {
        expect(JSON.parse(init.body as string)).toEqual({
          username: "flowers_bot",
        });
        pending = {
          ...pending,
          expires_at: new Date(Date.now() + 900000).toISOString(),
        };
        return json(pending, 201);
      }
      return json(pending);
    }
    return json(bot);
  });
  vi.stubGlobal("fetch", fetcher);
  await act(async () => {
    render(<Connection api={api} id="one" />);
  });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(3100);
  });
  expect(
    fetcher.mock.calls.filter(
      ([path, init]) =>
        String(path).endsWith("/connection") && init?.method === "POST",
    ),
  ).toHaveLength(1);
  expect(
    screen.getByRole("link", { name: /Подтвердить создание/ }),
  ).toBeInTheDocument();
  expect(
    screen.queryByRole("button", {
      name: /Проверить подключение|новую ссылку|Создать через менеджера/,
    }),
  ).not.toBeInTheDocument();
});

test("failed deletion preserves the bot and shows the server error in its confirmation", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (_path: unknown, init?: RequestInit) =>
      init?.method === "DELETE"
        ? json({ error: "Не удалось отключить бота. Повторите позже." }, 503)
        : json({ items: [bot] }),
    ),
  );
  const user = userEvent.setup();
  render(<BotList api={api} navigate={vi.fn()} userId="owner" />);
  await user.click(await screen.findByRole("button", { name: "Удалить бота" }));
  await user.click(
    within(screen.getByRole("dialog")).getByRole("button", {
      name: "Удалить навсегда",
    }),
  );
  expect(
    await within(screen.getByRole("dialog")).findByRole("alert"),
  ).toHaveTextContent("Не удалось отключить бота");
  await user.click(screen.getByRole("button", { name: "Отмена" }));
  expect(screen.getByRole("heading", { name: /Цветы/ })).toBeInTheDocument();
});

test("notification switch saves per bot and keeps the saved state if the server fails", async () => {
  let current = { ...bot, notify_new_orders: false };
  let fail = false;
  const fetcher = vi.fn(async (path: unknown, init?: RequestInit) => {
    const url = String(path);
    if (url.endsWith("/me")) return json({ ...profile, telegram_id: 123 });
    if (url.endsWith("/connection"))
      return json({ error: "Нет подключения" }, 404);
    if (init?.method === "PATCH") {
      if (fail) return json({ error: "Попробуйте позже" }, 503);
      expect(JSON.parse(init.body as string)).toEqual({
        notify_new_orders: true,
      });
      current = { ...current, notify_new_orders: true };
    }
    return json(current);
  });
  vi.stubGlobal("fetch", fetcher);
  const user = userEvent.setup();
  const first = render(<Connection api={api} id="one" />);
  await user.click(
    await screen.findByRole("switch", {
      name: "Получать уведомления о новых заявках",
    }),
  );
  await screen.findByText("Уведомления включены");
  expect(screen.getByRole("switch")).toBeChecked();
  first.unmount();
  render(<Connection api={api} id="one" />);
  expect(await screen.findByRole("switch")).toBeChecked();
  fail = true;
  await user.click(screen.getByRole("switch"));
  await screen.findByText("Попробуйте позже");
  expect(screen.getByRole("switch")).toBeChecked();
});

test("notification switch explains the Telegram confirmation requirement", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: unknown) =>
      String(path).endsWith("/me")
        ? json(profile)
        : String(path).endsWith("/connection")
          ? json({ error: "Нет подключения" }, 404)
          : json({ ...bot, notify_new_orders: false }),
    ),
  );
  render(<Connection api={api} id="one" />);
  expect(await screen.findByRole("switch")).toBeDisabled();
  expect(
    screen.getByText(
      "Подтвердите свой Telegram выше, чтобы включить уведомления.",
    ),
  ).toBeInTheDocument();
});
