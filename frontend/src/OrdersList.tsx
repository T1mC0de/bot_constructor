import { useEffect, useState } from "react";
import { errorMessage, getOrders, updateOrderStatus } from "./api.ts";
import type { Order, OrderStatus } from "./api.ts";
import { formatReceivedAt } from "./format.ts";

export default function OrdersList() {
  const [orders, setOrders] = useState<Order[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    let ignore = false;
    getOrders().then(
      (list) => {
        if (ignore) return;
        setOrders(list);
        setError(null);
        setLoading(false);
      },
      (err: unknown) => {
        if (ignore) return;
        setError(errorMessage(err));
        setLoading(false);
      },
    );
    return () => {
      ignore = true;
    };
  }, [attempt]);

  function refresh() {
    setError(null);
    setLoading(true);
    setAttempt((n) => n + 1);
  }

  return (
    <section className="orders" aria-labelledby="orders-title">
      <div className="orders-toolbar">
        <h2 id="orders-title">Заявки покупателей</h2>
        {orders !== null && orders.length > 0 && (
          <span className="hint">Заявок: {orders.length}</span>
        )}
        <button
          type="button"
          onClick={refresh}
          disabled={loading}
          aria-busy={loading}
        >
          Обновить
        </button>
      </div>

      {error !== null && (
        <div className="form-error" role="alert">
          <p>Не удалось загрузить заявки: {error}</p>
          {orders !== null && orders.length > 0 && (
            <p>Показаны данные последней успешной загрузки.</p>
          )}
        </div>
      )}

      {loading && orders === null && (
        <p className="status ui-loading" role="status">
          Загрузка…
        </p>
      )}
      {loading && orders !== null && (
        <p className="status" role="status">
          Обновляем заявки…
        </p>
      )}
      {!loading && error === null && orders?.length === 0 && (
        <div className="ui-card">
          <h3>Заявок пока нет</h3>
          <p className="hint">
            Здесь появятся ответы покупателей после прохождения анкеты.
          </p>
        </div>
      )}

      {orders !== null && orders.length > 0 && (
        <ol className="order-list" aria-label="Полученные заявки" role="list">
          {orders.toReversed().map((order) => (
            <li key={order.id}>
              <OrderCard order={order} />
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}

function OrderCard({ order }: { order: Order }) {
  const answers = order.answers ?? [];
  const [status, setStatus] = useState<OrderStatus>(order.status || "new");
  const [saving, setSaving] = useState(false);
  const [failure, setFailure] = useState("");
  async function changeStatus(value: OrderStatus) {
    setSaving(true);
    setFailure("");
    try {
      await updateOrderStatus(order.id, value);
      setStatus(value);
    } catch (error) {
      setFailure(errorMessage(error));
    } finally {
      setSaving(false);
    }
  }

  return (
    <article className="ui-card order" aria-labelledby={`order-${order.id}`}>
      <header className="order-header">
        <h3 id={`order-${order.id}`}>Заявка №{order.id}</h3>
        <time dateTime={order.received_at}>
          {formatReceivedAt(order.received_at)}
        </time>
        <span className="username">
          {order.username === "" ? "—" : `@${order.username}`}
        </span>
      </header>
      <label className="field">
        Статус заявки
        <select
          value={status}
          disabled={saving}
          onChange={(event) =>
            void changeStatus(event.target.value as OrderStatus)
          }
        >
          <option value="new">Новая</option>
          <option value="in_progress">В работе</option>
          <option value="done">Завершена</option>
        </select>
      </label>
      {failure && (
        <p role="alert" className="error">
          {failure}
        </p>
      )}
      {answers.length === 0 ? (
        <p className="hint">В заявке нет ответов.</p>
      ) : (
        <dl className="answers">
          {answers.map((answer, index) => (
            <div key={`${answer.question_id}-${index}`} className="answer">
              <dt>{answer.question_text}</dt>
              <dd>{answer.answer}</dd>
            </div>
          ))}
        </dl>
      )}
    </article>
  );
}
