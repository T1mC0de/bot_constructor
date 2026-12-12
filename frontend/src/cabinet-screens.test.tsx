import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import Connection from "./Connection.tsx";
import Applications from "./Applications.tsx";
import Statistics from "./Statistics.tsx";
import { CabinetAPI } from "./cabinet.ts";
import LegacyDrafts from "./LegacyDrafts.tsx";

const fetchMock = vi.fn<typeof fetch>();
const api = new CabinetAPI("session");
const bot = {
  id: "bot",
  name: "Цветы",
  status: "draft",
  username: "",
  telegram_id: 0,
  revision: 1,
  created_at: "2026-12-12T00:00:00Z",
};
function json(value: unknown, status = 200) {
  return new Response(JSON.stringify(value), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

test("connection waits for Telegram confirmation before publication and supports pause and share", async () => {
  let requested = false;
  let linked = false;
  let current = bot;
  fetchMock.mockImplementation(async (path, init) => {
    const url = String(path);
    if (url.endsWith("/me"))
      return json({
        id: "owner",
        email: "owner@example.test",
        name: "",
        telegram_id: 123,
      });
    if (url.endsWith("/connection")) {
      if (init?.method === "POST") {
        requested = true;
        return json(
          {
            status: "pending",
            url: "https://t.me/newbot/manager/flowers_bot",
            expires_at: "2099-01-01T00:00:00Z",
          },
          201,
        );
      }
      if (!requested) return json({ error: "ресурс не найден" }, 404);
      linked = true;
      current = {
        ...bot,
        status: "connected",
        username: "flowers_bot",
        telegram_id: 456,
      };
      return json({
        status: "connected",
        url: "https://t.me/newbot/manager/flowers_bot",
        expires_at: "2099-01-01T00:00:00Z",
      });
    }
    if (url.endsWith("/publish")) {
      expect(linked).toBe(true);
      current = { ...current, status: "active" };
      return json(current);
    }
    if (url.endsWith("/pause")) {
      current = { ...current, status: "paused" };
      return json(current);
    }
    if (url.endsWith("/share"))
      return json({ url: "https://t.me/flowers_bot" });
    return json(current);
  });
  render(<Connection api={api} id="bot" />);
  const user = userEvent.setup();
  await user.type(
    await screen.findByLabelText("Никнейм нового бота"),
    "flowers_bot",
  );
  expect(
    screen.queryByRole("button", { name: "Запустить бота" }),
  ).not.toBeInTheDocument();
  await user.click(
    screen.getByRole("button", { name: "Создать через менеджера" }),
  );
  expect(
    await screen.findByRole("link", {
      name: "Подтвердить создание в Telegram ↗",
    }),
  ).toHaveAttribute("href", "https://t.me/newbot/manager/flowers_bot");
  expect(screen.queryByRole("button", { name: "Проверить подключение" })).not.toBeInTheDocument();
  await user.click(
    await screen.findByRole("button", { name: "Запустить бота" }, { timeout: 5000 }),
  );
  expect(await screen.findByLabelText("Ссылка на бота")).toHaveValue(
    "https://t.me/flowers_bot",
  );
  await user.click(screen.getByRole("button", { name: "Поставить на паузу" }));
  await screen.findByRole("button", { name: "Запустить бота" });
  expect(screen.queryByLabelText("Ссылка на бота")).not.toBeInTheDocument();
}, 10000);

test("order status is committed only after success and retains last saved status on failure", async () => {
  const order = {
    id: "order",
    received_at: "2026-12-12T00:00:00Z",
    tg_user_id: 123,
    username: "buyer",
    answers: [
      { question_id: "q", question_text: "Что нужно?", answer: "Цветы" },
    ],
    status: "new",
  };
  fetchMock.mockImplementation(async (_path, init) => {
    if (init?.method === "PATCH")
      return json({ error: "сохранение недоступно" }, 503);
    return json(order);
  });
  render(
    <Applications api={api} id="bot" orderId="order" navigate={vi.fn()} />,
  );
  const select = await screen.findByLabelText("Статус заявки");
  await userEvent.selectOptions(select, "done");
  await screen.findByRole("alert");
  expect(select).toHaveValue("new");
  fetchMock.mockImplementation(async (_path, init) =>
    json(init?.method === "PATCH" ? { ...order, status: "done" } : order),
  );
  await userEvent.selectOptions(select, "done");
  await screen.findByText("Статус сохранён");
  expect(select).toHaveValue("done");
});

test("orders use status filter and cursor pagination", async () => {
  const order = {
    id: "order",
    received_at: "2026-12-12T00:00:00Z",
    tg_user_id: 123,
    username: "buyer",
    answers: [],
    status: "new",
  };
  fetchMock.mockImplementation(async (path) => {
    const url = String(path);
    return json({
      items: [order],
      next_cursor: url.includes("cursor=") ? "" : "next-order",
    });
  });
  render(<Applications api={api} id="bot" navigate={vi.fn()} />);
  await userEvent.click(
    await screen.findByRole("button", { name: "Следующая страница" }),
  );
  await waitFor(() =>
    expect(
      fetchMock.mock.calls.some(([url]) =>
        String(url).includes("cursor=next-order"),
      ),
    ).toBe(true),
  );
  await userEvent.selectOptions(screen.getByLabelText("Статус"), "done");
  await waitFor(() =>
    expect(
      fetchMock.mock.calls.some(
        ([url]) =>
          String(url).includes("status=done") &&
          !String(url).includes("cursor="),
      ),
    ).toBe(true),
  );
});

test("statistics renders server values and changes the period", async () => {
  fetchMock.mockResolvedValue(
    json({
      started: 20,
      answered: 10,
      submitted: 5,
      conversion: 0.25,
      by_day: [{ date: "2026-12-12", started: 20, answered: 10, submitted: 5 }],
      by_status: { new: 3, in_progress: 1, done: 1 },
    }),
  );
  render(<Statistics api={api} id="bot" />);
  expect(await screen.findByText(/Конверсия — 25\s?%/)).toBeVisible();
  await userEvent.selectOptions(screen.getByLabelText("Период"), "30");
  await waitFor(() =>
    expect(
      fetchMock.mock.calls.some(([url]) =>
        String(url).endsWith("statistics?days=30"),
      ),
    ).toBe(true),
  );
});

test("legacy import resumes existing server draft after failed survey save", async () => {
  localStorage.clear();
  const draft = {
    id: "legacy",
    name: "Старый бот",
    survey: {
      greeting: "Привет!",
      questions: [{ id: "q", text: "Что нужно?" }],
    },
  };
  localStorage.setItem("botconstructor-drafts-v1", JSON.stringify([draft]));
  let fail = true;
  fetchMock.mockImplementation(async (path, init) => {
    if (init?.method === "POST") return json({ ...bot, id: "imported" }, 201);
    if (String(path).endsWith("/survey")) {
      if (fail) {
        fail = false;
        return json({ error: "попробуйте позже" }, 503);
      }
      return json(draft.survey);
    }
    return json({ ...bot, id: "imported" });
  });
  render(<LegacyDrafts api={api} userId="owner" onImported={vi.fn()} />);
  await userEvent.click(
    screen.getByRole("button", { name: "Перенести в аккаунт" }),
  );
  await screen.findByRole("alert");
  expect(
    JSON.parse(localStorage.getItem("botconstructor-drafts-v1")!),
  ).toHaveLength(1);
  await userEvent.click(
    screen.getByRole("button", { name: "Перенести в аккаунт" }),
  );
  await waitFor(() =>
    expect(
      screen.queryByRole("button", { name: "Перенести в аккаунт" }),
    ).not.toBeInTheDocument(),
  );
  expect(
    fetchMock.mock.calls.filter(([, init]) => init?.method === "POST"),
  ).toHaveLength(1);
  expect(JSON.parse(localStorage.getItem("botconstructor-drafts-v1")!)).toEqual(
    [],
  );
});
