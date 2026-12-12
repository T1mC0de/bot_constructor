import { useCallback, useState } from "react";
import { CabinetAPI, orderStatuses } from "./cabinet.ts";
import { Failure, Loading } from "./ui.tsx";
import { useLoad } from "./useLoad.ts";

export default function Statistics({
  api,
  id,
}: {
  api: CabinetAPI;
  id: string;
}) {
  const [days, setDays] = useState(7);
  const load = useLoad(
    useCallback(() => api.statistics(id, days), [api, id, days]),
  );
  const data = load.data;
  return (
    <>
      <div className="page-heading">
        <h1>Статистика</h1>
        <button onClick={load.reload} disabled={load.loading}>
          Обновить
        </button>
      </div>
      <label className="field compact-field">
        Период
        <select
          aria-label="Период"
          value={days}
          onChange={(event) => setDays(Number(event.target.value))}
        >
          <option value={7}>Последние 7 дней</option>
          <option value={30}>Последние 30 дней</option>
        </select>
      </label>
      <p className="hint">Данные за календарные дни по UTC.</p>
      {load.loading && <Loading />}
      {load.error !== undefined && (
        <Failure error={load.error} retry={load.reload} />
      )}
      {!load.loading && data && (
        <>
          <div className="metric-grid">
            {[
              [data.started, "Начали диалог"],
              [data.answered, "Ответили на вопрос"],
              [data.submitted, "Оставили заявку"],
            ].map(([value, label]) => (
              <article className="ui-card metric" key={label}>
                <h2>{label}</h2>
                <strong>{value}</strong>
              </article>
            ))}
          </div>
          <section className="ui-card">
            <h2>От диалога до заявки</h2>
            <p>
              Конверсия —{" "}
              {new Intl.NumberFormat("ru-RU", {
                style: "percent",
                maximumFractionDigits: 1,
              }).format(data.conversion)}
            </p>
            <div
              className="funnel"
              aria-label="Количество уникальных покупателей"
            >
              {[
                [data.started, "Начали"],
                [data.answered, "Ответили"],
                [data.submitted, "Отправили"],
              ].map(([value, label]) => (
                <div className="funnel-row" key={label}>
                  <span>{label}</span>
                  <div className="funnel-track" aria-hidden="true">
                    <div
                      style={{
                        width:
                          String(
                            (Number(value) /
                              Math.max(
                                data.started,
                                data.answered,
                                data.submitted,
                                1,
                              )) *
                              100,
                          ) + "%",
                      }}
                    />
                  </div>
                  <strong>{value}</strong>
                </div>
              ))}
            </div>
            {data.started === 0 && data.submitted === 0 && (
              <p>
                За выбранный период ещё нет диалогов. Поделитесь ссылкой на
                бота.
              </p>
            )}
          </section>
          <section className="ui-card">
            <h2>Статусы заявок</h2>
            <dl className="status-counts">
              {Object.entries(orderStatuses).map(([value, label]) => (
                <div key={value}>
                  <dt>{label}</dt>
                  <dd>
                    {data.by_status[value as keyof typeof data.by_status]}
                  </dd>
                </div>
              ))}
            </dl>
          </section>
          <section className="ui-card">
            <h2>По дням</h2>
            <div className="data-table">
              <table>
                <thead>
                  <tr>
                    <th>Дата</th>
                    <th>Начали</th>
                    <th>Ответили</th>
                    <th>Заявки</th>
                  </tr>
                </thead>
                <tbody>
                  {data.by_day.map((day) => (
                    <tr key={day.date}>
                      <th scope="row">
                        {new Date(day.date + "T12:00:00Z").toLocaleDateString(
                          "ru-RU",
                          { timeZone: "UTC" },
                        )}
                      </th>
                      <td>{day.started}</td>
                      <td>{day.answered}</td>
                      <td>{day.submitted}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>
        </>
      )}
    </>
  );
}
