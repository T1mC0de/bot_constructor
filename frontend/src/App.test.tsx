import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, expect, test } from "vitest";
import App from "./App.tsx";

beforeEach(() => localStorage.clear());

test("creates independent drafts and keeps another-create action visible", async () => {
  render(<App />);
  const user = userEvent.setup();
  await user.click(screen.getByRole("button", { name: "Принимать заказы" }));
  expect(
    screen.getByRole("heading", { name: "Что бот спросит у клиента" }),
  ).toBeVisible();
  await user.click(screen.getAllByRole("button", { name: "Мои боты" })[0]);
  const main = screen.getByRole("main");
  expect(
    within(main).getByRole("heading", { name: /Принимать заказы/ }),
  ).toBeVisible();
  await user.click(
    screen.getByRole("button", { name: "+ Создать нового бота" }),
  );
  await user.click(screen.getByRole("button", { name: "Записывать клиентов" }));
  await user.click(screen.getAllByRole("button", { name: "Мои боты" })[0]);
  expect(within(screen.getByRole("main")).getAllByRole("article")).toHaveLength(
    2,
  );
});
