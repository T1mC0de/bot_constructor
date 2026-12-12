import { useCallback, useState } from "react";
import { CabinetAPI, orderStatuses } from "./cabinet.ts";
import type { Order } from "./cabinet.ts";
import type { OrderStatus } from "./api.ts";
import type { Navigate } from "./Bots.tsx";
import { Failure, Loading } from "./ui.tsx";
import { useLoad } from "./useLoad.ts";
import { formatReceivedAt as formatDate } from "./format.ts";

export default function Applications({
  api,
  id,
  orderId,
  navigate,
}: {
  api: CabinetAPI;
  id: string;
  orderId?: string;
  navigate: Navigate;
}) {
  const [filter, setFilter] = useState("");
  if (orderId)
    return (
      <OrderDetail
        key={orderId}
        api={api}
        id={id}
        orderId={orderId}
        navigate={navigate}
      />
    );
  return (
    <>
      <h1>Заявки</h1>
      <label className="field compact-field">
        Статус
        <select
          aria-label="Статус"
          value={filter}
          onChange={(event) => setFilter(event.target.value)}
        >
          <option value="">Все заявки</option>
          {Object.entries(orderStatuses).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </select>
      </label>
      <OrderListing
        key={filter}
        api={api}
        id={id}
        filter={filter}
        navigate={navigate}
      />
    </>
  );
}
function OrderListing({
  api,
  id,
  filter,
  navigate,
}: {
  api: CabinetAPI;
  id: string;
  filter: string;
  navigate: Navigate;
}) {
  const [cursors, setCursors] = useState([""]);
  const cursor = cursors[cursors.length - 1];
  const load = useLoad(
    useCallback(
      () => api.orders(id, filter, cursor),
      [api, id, filter, cursor],
    ),
  );
  return (
    <>
      <div className="action-row">
        <button disabled={load.loading} onClick={load.reload}>
          Обновить заявки
        </button>
      </div>
      {load.loading && <Loading />}
      {load.error !== undefined && (
        <Failure error={load.error} retry={load.reload} />
      )}
      {!load.loading && load.data && (
        <>
          {load.data.items.length === 0 && (
            <div className="ui-card">
              <h2>
                {filter ? "Заявок с этим статусом нет" : "Пока нет заявок"}
              </h2>
              <p>
                Ответы клиентов появятся после прохождения диалога в Telegram.
              </p>
              {!filter && (
                <button onClick={() => navigate("/bots/" + id + "/connection")}>
                  Поделиться ботом
                </button>
              )}
            </div>
          )}
          <ol className="order-list">
            {load.data.items.map((order) => (
              <li key={order.id}>
                <article className="ui-card">
                  <div className="order-header">
                    <h2>
                      {order.username ? "@" + order.username : "Покупатель"}
                    </h2>
                    <span className="status-pill">
                      {orderStatuses[order.status]}
                    </span>
                    <time dateTime={order.received_at}>
                      {formatDate(order.received_at)}
                    </time>
                  </div>
                  <p>{order.answers[0]?.answer || "Заявка без ответов"}</p>
                  <button
                    onClick={() =>
                      navigate("/bots/" + id + "/orders/" + order.id)
                    }
                  >
                    Открыть заявку
                  </button>
                </article>
              </li>
            ))}
          </ol>
          <div className="action-row">
            {cursors.length > 1 && (
              <button
                onClick={() => setCursors((current) => current.slice(0, -1))}
              >
                Предыдущая страница
              </button>
            )}
            {load.data.next_cursor && (
              <button
                onClick={() =>
                  setCursors((current) => [...current, load.data!.next_cursor])
                }
              >
                Следующая страница
              </button>
            )}
          </div>
        </>
      )}
    </>
  );
}
function OrderDetail({
  api,
  id,
  orderId,
  navigate,
}: {
  api: CabinetAPI;
  id: string;
  orderId: string;
  navigate: Navigate;
}) {
  const load = useLoad(
    useCallback(() => api.order(id, orderId), [api, id, orderId]),
  );
  return (
    <>
      <button onClick={() => navigate("/bots/" + id + "/orders")}>
        ← Все заявки
      </button>
      <h1>Заявка клиента</h1>
      {load.loading && <Loading />}
      {load.error !== undefined && (
        <Failure error={load.error} retry={load.reload} />
      )}
      {!load.loading && load.data && (
        <OrderForm api={api} botId={id} initial={load.data} />
      )}
    </>
  );
}
function OrderForm({
  api,
  botId,
  initial,
}: {
  api: CabinetAPI;
  botId: string;
  initial: Order;
}) {
  const [order, setOrder] = useState(initial);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  const [notice, setNotice] = useState("");
  async function change(status: OrderStatus) {
    setBusy(true);
    setError(undefined);
    setNotice("");
    try {
      setOrder(await api.updateOrder(botId, order.id, status));
      setNotice("Статус сохранён");
    } catch (failure) {
      setError(failure);
    } finally {
      setBusy(false);
    }
  }
  return (
    <article className="ui-card order">
      <div className="order-header">
        <h2>{order.username ? "@" + order.username : "Покупатель"}</h2>
        <time dateTime={order.received_at}>
          {formatDate(order.received_at)}
        </time>
      </div>
      <label className="field compact-field">
        Статус заявки
        <select
          aria-label="Статус заявки"
          disabled={busy}
          value={order.status}
          onChange={(event) => void change(event.target.value as OrderStatus)}
        >
          {Object.entries(orderStatuses).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </select>
      </label>
      <dl className="answers">
        {order.answers.map((answer, index) => (
          <div key={index} className="answer">
            <dt>{answer.question_text}</dt>
            <dd>{answer.answer}</dd>
          </div>
        ))}
      </dl>
      {order.answers.length === 0 && <p>В заявке нет ответов.</p>}
      {notice && (
        <p className="notice" role="status">
          {notice}
        </p>
      )}
      {error !== undefined && <Failure error={error} />}
    </article>
  );
}
