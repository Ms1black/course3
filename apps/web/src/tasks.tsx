import { useEffect, useState } from "react";
import { api, form, match, useAction, type Task, type Review } from "./api";
export function Tasks() {
  const [tasks, setTasks] = useState<Task[]>([]);
  const { run, busy, error } = useAction();
  const offset =
    Number(new URLSearchParams(location.search).get("offset")) || 0;
  useEffect(() => {
    void run(async () =>
      setTasks(
        (await api<{ items: Task[] }>(`tasks?limit=50&offset=${offset}`)).items,
      ),
    );
  }, []);
  return (
    <>
      <h1>Задачи</h1>
      <form
        onSubmit={(e) => {
          const d = form(e);
          void run(async () => {
            const t = await api<Task>("tasks", "POST", {
              title: d.get("title"),
              description: d.get("description"),
            });
            location.assign("/tasks/" + t.id);
          });
        }}
      >
        <label>
          Название <input name="title" required maxLength={500} />
        </label>{" "}
        <label>
          Описание <textarea name="description" />
        </label>{" "}
        <button disabled={busy}>Создать задачу</button>
      </form>
      <p role="alert">{error}</p>
      {busy ? (
        "Загрузка…"
      ) : tasks.length === 0 ? (
        "Задач нет."
      ) : (
        <ul>
          {tasks.map((t) => (
            <li key={t.id}>
              <a href={"/tasks/" + t.id}>{t.title}</a>
            </li>
          ))}
        </ul>
      )}
      {offset > 0 && <a href={"?offset=" + Math.max(0, offset - 50)}>Назад </a>}
      {tasks.length === 50 && <a href={"?offset=" + (offset + 50)}>Далее</a>}
    </>
  );
}
export function Detail({ id }: { id: string }) {
  const [task, setTask] = useState<Task>();
  const [document, setDocument] = useState(""),
    [parse, setParse] = useState("");
  const [review, setReview] = useState<Review>(),
    [draft, setDraft] = useState("");
  const { run, busy, error } = useAction();
  const path = "tasks/" + id;
  const show = (r: Review) => {
    if (r.task_id !== id) throw Error("Черновик относится к другой задаче.");
    setReview(r);
    setDraft(r.proposal ? JSON.stringify(r.proposal, null, 2) : r.draft);
  };
  useEffect(() => {
    void run(async () => {
      setTask(await api<Task>(path));
      const aid = new URLSearchParams(location.search).get("analysis");
      if (aid) show(await api<Review>("analyses/" + encodeURIComponent(aid)));
    });
  }, [id]);
  return (
    <>
      <h1>{task?.title ?? "Задача"}</h1>
      <p role="alert">{error}</p>
      {task && (
        <>
          <p>{task.description}</p>
          <ul>
            {task.subtasks.map((s) => (
              <li key={s.id}>
                {s.title} · {s.remaining_minutes} мин
              </li>
            ))}
          </ul>
          <fieldset disabled={busy}>
            <legend>Подзадачи</legend>
            <form
              onSubmit={(e) => {
                const d = form(e);
                void run(async () =>
                  setTask(
                    await api<Task>(
                      path + "/subtasks",
                      "POST",
                      {
                        title: d.get("title"),
                        estimated_minutes: Number(d.get("minutes")),
                      },
                      match(task.version),
                    ),
                  ),
                );
              }}
            >
              <label>
                Подзадача <input name="title" required />
              </label>{" "}
              <label>
                Минуты{" "}
                <input
                  type="number"
                  name="minutes"
                  min="5"
                  defaultValue="30"
                  required
                />
              </label>{" "}
              <button>Добавить</button>
            </form>
          </fieldset>
          <fieldset disabled={busy}>
            <legend>Документ и анализ</legend>
            <form
              onSubmit={(e) => {
                const d = form(e);
                void run(async () => {
                  setParse("");
                  setDocument("");
                  const uploaded = await api<{ id: string }>(
                    path + "/documents",
                    "POST",
                    d,
                  );
                  setDocument(uploaded.id);
                  const parsed = await api<{ parse_status: string }>(
                    "documents/" + uploaded.id + "/parse",
                    "POST",
                  );
                  setParse(parsed.parse_status);
                });
              }}
            >
              <label>
                PDF{" "}
                <input
                  type="file"
                  accept="application/pdf"
                  name="file"
                  required
                />
              </label>{" "}
              <button>Загрузить и разобрать</button>
            </form>
            <p role="status">
              {parse === "ready"
                ? "Текст извлечён."
                : parse
                  ? "Не удалось извлечь текст из PDF."
                  : ""}
            </p>
            <button
              disabled={!!document && parse !== "ready"}
              onClick={() =>
                run(async () => {
                  const a = await api<{ id: string }>(
                    path + "/analyses",
                    "POST",
                    document ? { document_id: document } : {},
                  );
                  history.replaceState(null, "", "?analysis=" + a.id);
                  show(await api<Review>("analyses/" + a.id));
                })
              }
            >
              Получить черновик AI
            </button>
          </fieldset>
          {review && (
            <fieldset disabled={busy || review.status === "approved"}>
              <legend>Проверка черновика</legend>
              <label>
                Подзадачи и оценки (JSON){" "}
                <textarea
                  rows={12}
                  cols={50}
                  value={draft}
                  onChange={(e) => setDraft(e.target.value)}
                />
              </label>{" "}
              <button
                onClick={() =>
                  run(async () => {
                    let value;
                    try {
                      value = JSON.parse(draft);
                    } catch {
                      throw Error("Ошибка формата JSON.");
                    }
                    show(
                      await api<Review>(
                        "analyses/" + review.id,
                        "PATCH",
                        value,
                        match(review.version),
                      ),
                    );
                  })
                }
              >
                Сохранить правки
              </button>{" "}
              <button
                disabled={
                  !review.valid ||
                  draft !== JSON.stringify(review.proposal, null, 2)
                }
                onClick={() =>
                  run(async () => {
                    show(
                      await api<Review>(
                        "analyses/" + review.id + "/approve",
                        "POST",
                        { task_version: review.task_version },
                        match(review.version),
                      ),
                    );
                    setTask(await api<Task>(path));
                  })
                }
              >
                {review.status === "approved"
                  ? "Утверждено"
                  : "Утвердить подзадачи"}
              </button>
            </fieldset>
          )}
        </>
      )}
      {busy && <p role="status">Загрузка…</p>}
    </>
  );
}
