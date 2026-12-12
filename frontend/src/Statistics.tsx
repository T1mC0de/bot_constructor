import { useCallback, useMemo, useState } from "react";
import { CabinetAPI, orderStatuses } from "./cabinet.ts";
import { Failure, Loading } from "./ui.tsx";
import { useLoad } from "./useLoad.ts";

const emptyIds: string[] = [];

export default function Statistics({
  api,
  id,
  ids = emptyIds,
}: {
  api: CabinetAPI;
  id?: string;
  ids?: string[];
}) {
  const [days, setDays] = useState(7);
  const load = useLoad(
    useCallback(async () => {
      const results = await Promise.all(
        (id ? [id] : ids).map((botId) => api.statistics(botId, days)),
      );
      const total = {
        started: 0,
        answered: 0,
        submitted: 0,
        conversion: 0,
        by_status: { new: 0, in_progress: 0, done: 0 },
        by_day: [] as {
          date: string;
          started: number;
          answered: number;
          submitted: number;
        }[],
      };
      const dates = new Map<
        string,
        { date: string; started: number; answered: number; submitted: number }
      >();
      for (const result of results) {
        total.started += result.started;
        total.answered += result.answered;
        total.submitted += result.submitted;
        for (const status of ["new", "in_progress", "done"] as const)
          total.by_status[status] += result.by_status[status];
        for (const day of result.by_day) {
          const previous = dates.get(day.date) || {
            date: day.date,
            started: 0,
            answered: 0,
            submitted: 0,
          };
          dates.set(day.date, {
            date: day.date,
            started: previous.started + day.started,
            answered: previous.answered + day.answered,
            submitted: previous.submitted + day.submitted,
          });
        }
      }
      total.conversion = total.started ? total.submitted / total.started : 0;
      total.by_day = [...dates.values()].sort((a, b) =>
        a.date.localeCompare(b.date),
      );
      return total;
    }, [api, id, ids, days]),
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

export function AccountStatistics({
  api,
  selected,
  navigate,
}: {
  api: CabinetAPI;
  selected: string;
  navigate: (path: string) => void;
}) {
  const bots = useLoad(useCallback(() => api.bots(), [api]));
  const ids = useMemo(
    () => bots.data?.items.map((bot) => bot.id) || [],
    [bots.data],
  );
  if (bots.loading) return <Loading />;
  if (bots.error !== undefined)
    return <Failure error={bots.error} retry={bots.reload} />;
  const found = !selected || ids.includes(selected);
  return (
    <>
      <p className="nav-caption">Аккаунт / Статистика</p>
      <label className="field compact-field">
        Бот
        <select
          value={selected}
          onChange={(event) =>
            navigate(
              "/account/statistics" +
                (event.target.value ? "/" + event.target.value : ""),
            )
          }
        >
          <option value="">Все боты</option>
          {bots.data?.items.map((bot) => (
            <option key={bot.id} value={bot.id}>
              {bot.name}
            </option>
          ))}
          {!found && <option value={selected}>Бот недоступен</option>}
        </select>
      </label>
      {!ids.length ? (
        <section className="ui-card">
          <h1>Статистика</h1>
          <p>Создайте первого бота, чтобы здесь появились диалоги и заявки.</p>
        </section>
      ) : found ? (
        <>
          <Statistics api={api} id={selected || undefined} ids={ids} />
          {!selected && (
            <p className="hint">
              Показатели суммируются по ботам: один покупатель в двух ботах
              учитывается отдельно.
            </p>
          )}
        </>
      ) : (
        <p role="alert" className="form-error">
          Бот удалён или недоступен. Выберите другой.
        </p>
      )}
    </>
  );
}
