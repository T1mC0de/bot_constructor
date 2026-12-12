import { render, screen, within, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import App from "./App.tsx";

const survey = {
  greeting: "Здравствуйте!",
  questions: [{ id: "q1", text: "Какая услуга?" }],
};
const profile = {
  id: "owner",
  email: "owner@example.test",
  name: "",
  telegram_id: 0,
};
const bot = {
  id: "bot-one",
  name: "Студия",
  status: "draft",
  username: "",
  telegram_id: 0,
  revision: 1,
  created_at: "2026-12-12T00:00:00Z",
};
const fetchMock = vi.fn<typeof fetch>();
function json(value: unknown, status = 200) {
  return new Response(JSON.stringify(value), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}
beforeEach(() => {
  sessionStorage.clear();
  localStorage.clear();
  window.history.replaceState(null, "", "/");
  vi.stubGlobal("fetch", fetchMock);
});
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

test("landing intent survives email login, creates server bot and saves answer buttons with revision", async () => {
  fetchMock.mockImplementation(async (path, init) => {
    const url = String(path);
    if (url.endsWith("/auth/challenges"))
      return json(
        { challenge_id: "challenge", expires_at: "2099-01-01T00:00:00Z" },
        202,
      );
    if (url.endsWith("/auth/sessions"))
      return json(
        {
          access_token: "session",
          expires_at: "2099-01-01T00:00:00Z",
          user: profile,
        },
        201,
      );
    if (url.endsWith("/me")) return json(profile);
    if (url.endsWith("/templates"))
      return json({
        items: [{ id: "booking", name: "Записывать клиентов", survey }],
      });
    if (url.endsWith("/bots") && init?.method === "POST") return json(bot, 201);
    if (url.endsWith("/bots/bot-one")) return json(bot);
    if (url.endsWith("/survey"))
      return init?.method === "PUT"
        ? json(JSON.parse(init.body as string))
        : json(survey);
    throw new Error("Unexpected request " + url);
  });
  render(<App />);
  const user = userEvent.setup();
  await user.click(screen.getByRole("button", { name: "Записывать клиентов" }));
  await user.type(await screen.findByLabelText("Ваше имя"), "Анна");
  await user.type(
    await screen.findByLabelText("Электронная почта"),
    "owner@example.test",
  );
  await user.click(screen.getByRole("button", { name: "Получить код" }));
  await user.type(await screen.findByLabelText("Код из письма"), "654321");
  await user.click(screen.getByRole("button", { name: "Подтвердить и войти" }));
  expect(
    await screen.findByRole("button", { name: /Записывать клиентов/ }),
  ).toHaveAttribute("aria-pressed", "true");
  await user.type(screen.getByLabelText("Название бота"), "Студия");
  await user.click(screen.getByRole("button", { name: "Настроить вопросы →" }));
  await screen.findByLabelText("Приветствие");
  await user.type(
    screen.getByLabelText("Кнопки ответа · необязательно"),
    "Маникюр\nПедикюр",
  );
  await user.click(screen.getByRole("button", { name: "Сохранить" }));
  await screen.findByText("Анкета сохранена");
  const call = fetchMock.mock.calls.find(
    ([path, init]) =>
      String(path).endsWith("/survey") && init?.method === "PUT",
  );
  expect(call?.[1]?.headers).toMatchObject({
    "If-Match": "1",
    Authorization: "Bearer session",
  });
  expect(JSON.parse(call?.[1]?.body as string).questions[0].options).toEqual([
    "Маникюр",
    "Педикюр",
  ]);
  expect(
    fetchMock.mock.calls.some(([path]) => String(path).includes("/api/v1/")),
  ).toBe(false);
});

test("failed save keeps edited question and a conflict offers explicit reload", async () => {
  sessionStorage.setItem("botconstructor-session-v2", "session");
  window.history.replaceState(null, "", "/#/bots/bot-one/editor");
  fetchMock.mockImplementation(async (path, init) => {
    if (String(path).endsWith("/me")) return json(profile);
    if (String(path).endsWith("/survey"))
      return init?.method === "PUT"
        ? json({ error: "анкета изменилась" }, 409)
        : json(survey);
    return json(bot);
  });
  render(<App />);
  const user = userEvent.setup();
  const input = await screen.findByLabelText("Текст");
  await user.clear(input);
  await user.type(input, "Мой изменённый вопрос");
  await user.click(screen.getByRole("button", { name: "Сохранить" }));
  await screen.findByRole("button", { name: "Загрузить актуальную версию" });
  expect(input).toHaveValue("Мой изменённый вопрос");
  expect(
    screen.getByRole("button", { name: "Дальше · подключить Telegram" }),
  ).toBeDisabled();
});

test("deleting a bot requires confirmation and only removes it after successful response", async () => {
  sessionStorage.setItem("botconstructor-session-v2", "session");
  window.history.replaceState(null, "", "/#/bots");
  let deleted = false;
  fetchMock.mockImplementation(async (path, init) => {
    if (String(path).endsWith("/me")) return json(profile);
    if (init?.method === "DELETE") {
      deleted = true;
      return new Response(null, { status: 204 });
    }
    return json({ items: deleted ? [] : [bot] });
  });
  render(<App />);
  const user = userEvent.setup();
  await user.click(await screen.findByRole("button", { name: "Удалить бота" }));
  const dialog = screen.getByRole("dialog");
  expect(deleted).toBe(false);
  await user.click(
    within(dialog).getByRole("button", { name: "Удалить навсегда" }),
  );
  await screen.findByRole("heading", { name: "Создайте первого бота" });
  expect(deleted).toBe(true);
  expect(
    screen.getByRole("button", { name: "+ Создать нового бота" }),
  ).toBeVisible();
});

test("expired session returns to login and clears stored credentials", async () => {
  sessionStorage.setItem("botconstructor-session-v2", "expired");
  window.history.replaceState(null, "", "/#/bots");
  fetchMock.mockResolvedValue(json({ error: "сессия истекла" }, 401));
  render(<App />);
  await screen.findByRole("heading", { name: "Вход" });
  expect(sessionStorage.getItem("botconstructor-session-v2")).toBeNull();
  await waitFor(() =>
    expect(screen.getByText("Сессия истекла. Войдите снова.")).toBeVisible(),
  );
});

test("opening a specific order resumes that order after email login", async () => {
  window.history.replaceState(null, "", "/#/bots/bot-one/orders/order-one");
  fetchMock.mockImplementation(async (path) => {
    const url = String(path);
    if (url.endsWith("/auth/challenges"))
      return json(
        { challenge_id: "c", expires_at: "2099-01-01T00:00:00Z" },
        202,
      );
    if (url.endsWith("/auth/sessions"))
      return json(
        {
          access_token: "s",
          user: profile,
          expires_at: "2099-01-01T00:00:00Z",
        },
        201,
      );
    if (url.endsWith("/me")) return json(profile);
    if (url.endsWith("/orders/order-one"))
      return json({
        id: "order-one",
        received_at: "2026-12-12T00:00:00Z",
        tg_user_id: 123,
        username: "buyer",
        answers: [
          { question_id: "q", question_text: "Услуга?", answer: "Печать" },
        ],
        status: "new",
      });
    return json(bot);
  });
  render(<App />);
  const user = userEvent.setup();
  await user.type(
    await screen.findByLabelText("Электронная почта"),
    "owner@example.test",
  );
  await user.click(screen.getByRole("button", { name: "Получить код" }));
  await user.type(await screen.findByLabelText("Код из письма"), "123456");
  await user.click(screen.getByRole("button", { name: "Подтвердить и войти" }));
  expect(await screen.findByText("Печать")).toBeInTheDocument();
  expect(window.location.hash).toBe("#/bots/bot-one/orders/order-one");
});
