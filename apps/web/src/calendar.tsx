import { useEffect, useRef, useState } from "react";
import { api, csrf, Failure, form, useAction, type Block, type Plan } from "./api";
export interface Saved {
  owner: string;
  plan: Plan;
  names: Record<string, string>;
}
const key = "y.approved-plan.v1";
export function saved(): Saved | null {
  try {
    return JSON.parse(localStorage.getItem(key) ?? "null");
  } catch {
    return null;
  }
}
export function forget() {
  localStorage.removeItem(key);
}
function Blocks({
  rows,
  names,
}: {
  rows: Block[];
  names: Record<string, string>;
}) {
  return rows.length ? (
    <ol>
      {rows.map((b) => (
        <li key={b.start_at + b.subtask_id}>
          {new Date(b.start_at).toLocaleString("ru")} —{" "}
          {new Date(b.end_at).toLocaleTimeString("ru")} ·{" "}
          {names[b.subtask_id] ?? b.subtask_id}
        </li>
      ))}
    </ol>
  ) : (
    <p>Нет блоков.</p>
  );
}
export function Calendar({
  owner,
  offline,
  today,
}: {
  owner: string;
  offline: boolean;
  today: boolean;
}) {
  const [current, setCurrent] = useState<Saved | null>(null),
    [proposal, setProposal] = useState<Plan>(),
    [names, setNames] = useState<Record<string, string>>({});
  const { busy, error, run } = useAction();
  const attempt = useRef({ payload: "", key: "" });
  async function titles(blocks: Block[]) {
    const labels = { ...names };
    for (const id of new Set(blocks.map((b) => b.subtask_id))) {
      if (!labels[id])
        try {
          labels[id] = (
            await api<{ subtask: { title: string } }>("subtasks/" + id)
          ).subtask.title;
        } catch (e) {
          if (!(e instanceof Failure && e.status === 404)) throw e;
        }
    }
    return labels;
  }
  async function store(plan: Plan) {
    const token = csrf;
    const snapshot = { owner, plan, names: await titles(plan.blocks) };
    if (!token || csrf !== token) return;
    setCurrent(snapshot);
    setNames(snapshot.names);
    localStorage.setItem(key, JSON.stringify(snapshot));
  }
  useEffect(() => {
    const cached = saved();
    if (cached?.owner === owner) {
      setCurrent(cached);
      setNames(cached.names);
    }
    if (!offline)
      void run(async () => {
        try {
          await store(await api<Plan>("plans/current"));
        } catch (e) {
          if (e instanceof Failure && e.status === 404) {
            forget();
            setCurrent(null);
          } else throw e;
        }
      });
  }, [owner, offline]);
  const rows = (current?.plan.blocks ?? []).filter(
    (b) =>
      !today ||
      new Date(b.start_at).toDateString() === new Date().toDateString(),
  );
  async function generate(disruption?: { start_at: string; end_at: string }) {
    const body = disruption ? { disruption } : {};
    const payload = JSON.stringify(body);
    if (attempt.current.payload !== payload)
      attempt.current = { payload, key: crypto.randomUUID() };
    const p = await api<Plan>(
      (disruption ? "replans" : "plans") + "/proposals",
      "POST",
      body,
      { "Idempotency-Key": attempt.current.key },
    );
    attempt.current.payload = "";
    setProposal(p);
    setNames(await titles([...p.blocks, ...p.removed]));
  }
  return (
    <>
      <h1>{today ? "Сегодня" : "Календарь"}</h1>
      {offline && (
        <p role="status">
          Без сети. Сохранённый план доступен только для чтения.
        </p>
      )}
      <p role="alert">{error}</p>
      {busy && <p role="status">Загрузка…</p>}
      {current ? (
        <>
          <h2>Утверждённый план</h2>
          <Blocks rows={rows} names={names} />
        </>
      ) : (
        <p>Утверждённого плана пока нет.</p>
      )}
      {!offline && !today && (
        <fieldset disabled={busy}>
          <legend>Планирование</legend>
          <button onClick={() => run(() => generate())}>Рассчитать план</button>
          <form
            onSubmit={(e) => {
              const d = form(e);
              void run(() =>
                generate({
                  start_at: new Date(String(d.get("start"))).toISOString(),
                  end_at: new Date(String(d.get("end"))).toISOString(),
                }),
              );
            }}
          >
            <label>
              Занят с <input type="datetime-local" name="start" required />
            </label>{" "}
            <label>
              до <input type="datetime-local" name="end" required />
            </label>{" "}
            <button>Перепланировать</button>
          </form>
          {proposal && (
            <>
              <h2>Предложение</h2>
              {proposal.status === "infeasible" && (
                <p role="alert">
                  Не удалось разместить {proposal.deficit_minutes} мин. Измените
                  доступность или дедлайн.
                </p>
              )}
              <h3>Добавятся</h3>
              <Blocks rows={proposal.added} names={names} />
              <h3>Уберутся</h3>
              <Blocks rows={proposal.removed} names={names} />
              {proposal.status === "proposal" && (
                <button
                  onClick={() =>
                    run(async () => {
                      const p = await api<Plan>(
                        "plans/proposals/" + proposal.id + "/approve",
                        "POST",
                      );
                      await store(p);
                      setProposal(undefined);
                    })
                  }
                >
                  Утвердить план
                </button>
              )}
            </>
          )}
        </fieldset>
      )}
    </>
  );
}
