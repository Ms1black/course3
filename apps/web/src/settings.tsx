import { useEffect, useState } from "react";
import { api, Failure, form, useAction } from "./api";
type Pref = {
  timezone: string;
  day_max_minutes: number;
  buffer_minutes: number;
  default_min_block: number;
  version: number;
};
export function Settings() {
  const { error, busy, run } = useAction();
  const [prefs, set] = useState<Pref>(),
    [consent, allow] = useState(false),
    [message, say] = useState("");
  useEffect(() => {
    void run(async () => {
      allow((await api<{ allowed: boolean }>("consent/ai")).allowed);
      try {
        set(await api<Pref>("preferences"));
      } catch (e) {
        if (!(e instanceof Failure && e.status === 404)) throw e;
        set({
          timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
          day_max_minutes: 240,
          buffer_minutes: 30,
          default_min_block: 5,
          version: 0,
        });
      }
    });
  }, []);
  return (
    <>
      <h1>Настройки</h1>
      <p role="alert">{error}</p>
      <p role="status">{busy ? "Загрузка…" : message}</p>
      <fieldset disabled={busy || !prefs}>
        <legend>AI и расписание</legend>
        <label>
          <input
            type="checkbox"
            checked={consent}
            onChange={(e) => {
              const allowed = e.target.checked;
              void run(async () =>
                allow(
                  (
                    await api<{ allowed: boolean }>("consent/ai", "PUT", {
                      allowed,
                    })
                  ).allowed,
                ),
              );
            }}
          />
          Разрешаю отправку текста задачи и выбранного документа в GigaChat
        </label>
        {prefs && (
          <form
            key={prefs.version}
            onSubmit={(e) => {
              const d = form(e);
              void run(async () => {
                set(
                  await api<Pref>("preferences", "PUT", {
                    timezone: d.get("zone"),
                    day_max_minutes: Number(d.get("daily")),
                    buffer_minutes: Number(d.get("buffer")),
                    default_min_block: Number(d.get("minimum")),
                    version: prefs.version,
                  }),
                );
                say("Настройки сохранены.");
              });
            }}
          >
            <label>
              Часовой пояс{" "}
              <input name="zone" defaultValue={prefs.timezone} required />
            </label>{" "}
            <label>
              Минут в день{" "}
              <input
                type="number"
                min="5"
                max="1440"
                name="daily"
                defaultValue={prefs.day_max_minutes}
                required
              />
            </label>{" "}
            <label>
              Резерв{" "}
              <input
                type="number"
                min="0"
                name="buffer"
                defaultValue={prefs.buffer_minutes}
                required
              />
            </label>{" "}
            <label>
              Минимальная сессия{" "}
              <input
                type="number"
                min="5"
                name="minimum"
                defaultValue={prefs.default_min_block}
                required
              />
            </label>{" "}
            <button>Сохранить настройки</button>
          </form>
        )}
        <form
          onSubmit={(e) => {
            const d = form(e);
            const minutes = (key: string) => {
              const [h, m] = String(d.get(key)).split(":").map(Number);
              return h * 60 + m;
            };
            void run(async () => {
              if (!prefs?.version) throw Error("Сначала сохраните настройки.");
              await api("availability-rules", "POST", {
                type: "available",
                timezone: prefs.timezone,
                weekdays: d.getAll("weekday").map(Number),
                start_minute: minutes("start"),
                end_minute: minutes("end"),
              });
              say("Интервал добавлен.");
            });
          }}
        >
          <fieldset>
            <legend>Еженедельная доступность</legend>
            {["Вс", "Пн", "Вт", "Ср", "Чт", "Пт", "Сб"].map((v, i) => (
              <label key={v}>
                <input
                  type="checkbox"
                  name="weekday"
                  value={i}
                  defaultChecked={i > 0 && i < 6}
                />
                {v}{" "}
              </label>
            ))}
            <label>
              С <input type="time" name="start" defaultValue="09:00" required />
            </label>{" "}
            <label>
              До <input type="time" name="end" defaultValue="18:00" required />
            </label>{" "}
            <button>Добавить интервал</button>
          </fieldset>
        </form>
      </fieldset>
    </>
  );
}
