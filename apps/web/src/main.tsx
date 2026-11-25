import React, { useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import { api, Failure, form, session, useAction, type Me } from "./api";
import { Calendar, forget, saved } from "./calendar";
import { Tasks, Detail } from "./tasks";
import { Settings } from "./settings";
function App() {
  const [owner, setOwner] = useState(""),
    [offline, setOffline] = useState(false),
    [loading, setLoading] = useState(true),
    [setup, setSetup] = useState(false),
    [note, setNote] = useState("");
  const { error, busy, run } = useAction();
  const path = location.pathname;
  const generation = useRef(0);
  const logoutKey = "y.logout";
  function clear() {
    generation.current++;
    setLoading(false);
    setSetup(false);
    setNote("");
    session("");
    forget();
    setOwner("");
    setOffline(false);
  }
  async function restore() {
    const version = ++generation.current;
    setLoading(true);
    try {
      const me = await api<Me>("me");
      if (version !== generation.current) return;
      if (saved()?.owner !== me.id) forget();
      session(me.csrf_token);
      setOwner(me.id);
      setOffline(false);
      setNote("");
    } catch (e) {
      if (version !== generation.current) return;
      if (e instanceof TypeError && !navigator.onLine) {
        setOffline(true);
        setOwner(saved()?.owner ?? "");
        setNote("Нет связи с сервером.");
      } else if (e instanceof Failure && e.status === 401) {
        clear();
      } else {
        setNote("Не удалось проверить сессию.");
        setOwner("");
      }
    } finally {
      if (version === generation.current) setLoading(false);
    }
  }
  useEffect(() => {
    void restore();
    const disconnected = () => {
      setOffline(true);
    };
    const ended = () => {
      clear();
      localStorage.setItem(logoutKey, crypto.randomUUID());
    };
    const storage = (event: StorageEvent) => {
      if (event.key === logoutKey || event.key === null) clear();
    };
    window.addEventListener("storage", storage);
    window.addEventListener("session-ended", ended);
    window.addEventListener("online", restore);
    window.addEventListener("offline", disconnected);
    return () => {
      window.removeEventListener("storage", storage);
      window.removeEventListener("session-ended", ended);
      window.removeEventListener("online", restore);
      window.removeEventListener("offline", disconnected);
    };
  }, []);
  if (loading) return <p role="status">Загрузка…</p>;
  if (!owner)
    return (
      <>
        <h1>{setup ? "Создание владельца" : "Вход"}</h1>
        <p role="alert">{error || note}</p>
        <form
          onSubmit={(e) => {
            const d = form(e);
            void run(async () => {
              const credentials = {
                email: d.get("email"),
                password: d.get("password"),
              };
              if (setup) await api("setup/owner", "POST", credentials);
              await api("auth/login", "POST", {
                ...credentials,
                client: "web",
              });
              await restore();
            });
          }}
        >
          <label>
            Почта{" "}
            <input name="email" type="email" required autoComplete="username" />
          </label>{" "}
          <label>
            Пароль{" "}
            <input
              name="password"
              type="password"
              minLength={setup ? 12 : 1}
              required
              autoComplete={setup ? "new-password" : "current-password"}
            />
          </label>{" "}
          <button disabled={busy || offline}>
            {setup ? "Создать и войти" : "Войти"}
          </button>
        </form>
        <button onClick={() => setSetup(!setup)}>
          {setup ? "К входу" : "Первый запуск"}
        </button>
      </>
    );
  return (
    <>
      <nav aria-label="Разделы">
        <a href="/today">Сегодня</a> · <a href="/calendar">Календарь</a>
        {!offline && (
          <>
            {" "}
            · <a href="/tasks">Задачи</a> · <a href="/settings">Настройки</a> ·{" "}
            <button
              disabled={busy}
              onClick={() =>
                run(async () => {
                  await api("auth/logout", "POST");
                  window.dispatchEvent(new Event("session-ended"));
                })
              }
            >
              Выйти
            </button>
          </>
        )}
      </nav>
      {error && <p role="alert">{error}</p>}
      {offline || ["/", "/today", "/calendar"].includes(path) ? (
        <Calendar
          owner={owner}
          today={!offline && path !== "/calendar"}
          offline={offline}
        />
      ) : path === "/settings" ? (
        <Settings />
      ) : path === "/tasks" ? (
        <Tasks />
      ) : /^\/tasks\/[\da-f-]+$/.test(path) ? (
        <Detail id={path.split("/")[2]} />
      ) : (
        <h1>Страница не найдена</h1>
      )}
    </>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
if (import.meta.env.PROD && "serviceWorker" in navigator)
  navigator.serviceWorker.register("/sw.js").catch(() => {});
