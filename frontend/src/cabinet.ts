import { ApiError, request } from "./api.ts";
import type { Answer, OrderStatus, Survey } from "./api.ts";

export interface User {
  id: string;
  email: string;
  name: string;
  telegram_id: number;
}
export interface Challenge {
  challenge_id: string;
  expires_at: string;
}
export interface Session {
  access_token: string;
  expires_at: string;
  user: User;
}
export interface Bot {
  notify_new_orders: boolean;
  id: string;
  name: string;
  status: "draft" | "connected" | "active" | "paused";
  username: string;
  telegram_id: number;
  revision: number;
  created_at: string;
}
export interface Template {
  id: string;
  name: string;
  survey: Survey;
}
export interface Connection {
  status: "pending" | "connected";
  url: string;
  expires_at: string;
}
export interface TelegramLink {
  url: string;
  expires_at: string;
}
export interface Order {
  id: string;
  received_at: string;
  tg_user_id: number;
  username: string;
  answers: Answer[];
  status: OrderStatus;
}
export interface OrderPage {
  items: Order[];
  next_cursor: string;
}
export interface Statistics {
  started: number;
  answered: number;
  submitted: number;
  conversion: number;
  by_day: {
    date: string;
    started: number;
    answered: number;
    submitted: number;
  }[];
  by_status: Record<OrderStatus, number>;
}
const base = "/api/v2";
const botPath = (id: string) => base + "/bots/" + encodeURIComponent(id);
export function requestCode(email: string, name?: string) {
  return request<Challenge>("POST", base + "/auth/challenges", {
    email,
    ...(name ? { name } : {}),
  });
}
export function verifyCode(
  challenge_id: string,
  code: string,
  intent?: "login" | "register",
  name?: string,
) {
  return request<Session>("POST", base + "/auth/sessions", {
    challenge_id,
    code,
    ...(intent ? { intent, ...(intent === "register" ? { name } : {}) } : {}),
  });
}
export class CabinetAPI {
  readonly token: string;
  constructor(token: string) {
    this.token = token;
  }
  private async call<T>(
    method: string,
    path: string,
    body?: unknown,
    headers?: Record<string, string>,
  ): Promise<T> {
    try {
      return await request<T>(method, path, body, {
        token: this.token,
        headers,
      });
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) {
        window.dispatchEvent(
          new CustomEvent("cabinet-session-expired", { detail: this.token }),
        );
      }
      throw error;
    }
  }
  profile() {
    return this.call<User>("GET", base + "/me");
  }
  updateProfile(name: string) {
    return this.call<User>("PATCH", base + "/me", { name });
  }
  logout() {
    return this.call<void>("DELETE", base + "/auth/session");
  }
  telegramLink() {
    return this.call<TelegramLink>("POST", base + "/me/telegram-link");
  }
  templates() {
    return this.call<{ items: Template[] }>("GET", base + "/templates");
  }
  bots() {
    return this.call<{ items: Bot[] }>("GET", base + "/bots");
  }
  createBot(name: string, template_id: string) {
    return this.call<Bot>("POST", base + "/bots", { name, template_id });
  }
  bot(id: string) {
    return this.call<Bot>("GET", botPath(id));
  }
  renameBot(id: string, name: string) {
    return this.call<Bot>("PATCH", botPath(id), { name });
  }
  updateNotifications(id: string, notify_new_orders: boolean) {
    return this.call<Bot>("PATCH", botPath(id), { notify_new_orders });
  }
  deleteBot(id: string) {
    return this.call<void>("DELETE", botPath(id));
  }
  survey(id: string) {
    return this.call<Survey>("GET", botPath(id) + "/survey");
  }
  saveSurvey(id: string, survey: Survey, revision: number) {
    return this.call<Survey>("PUT", botPath(id) + "/survey", survey, {
      "If-Match": String(revision),
    });
  }
  connect(id: string, username: string) {
    return this.call<Connection>("POST", botPath(id) + "/connection", {
      username,
    });
  }
  connection(id: string) {
    return this.call<Connection>("GET", botPath(id) + "/connection");
  }
  publish(id: string) {
    return this.call<Bot>("POST", botPath(id) + "/publish");
  }
  pause(id: string) {
    return this.call<Bot>("POST", botPath(id) + "/pause");
  }
  share(id: string) {
    return this.call<{ url: string }>("GET", botPath(id) + "/share");
  }
  orders(id: string, status = "", cursor = "") {
    const query = new URLSearchParams({ limit: "20" });
    if (status) query.set("status", status);
    if (cursor) query.set("cursor", cursor);
    return this.call<OrderPage>("GET", botPath(id) + "/orders?" + query);
  }
  order(id: string, order: string) {
    return this.call<Order>(
      "GET",
      botPath(id) + "/orders/" + encodeURIComponent(order),
    );
  }
  updateOrder(id: string, order: string, status: OrderStatus) {
    return this.call<Order>(
      "PATCH",
      botPath(id) + "/orders/" + encodeURIComponent(order) + "/status",
      { status },
    );
  }
  statistics(id: string, days: number) {
    return this.call<Statistics>(
      "GET",
      botPath(id) + "/statistics?days=" + days,
    );
  }
}
export const botStatuses: Record<Bot["status"], string> = {
  draft: "Черновик",
  connected: "Готов к запуску",
  active: "Работает",
  paused: "На паузе",
};
export const orderStatuses: Record<OrderStatus, string> = {
  new: "Новая",
  in_progress: "В работе",
  done: "Завершена",
};
