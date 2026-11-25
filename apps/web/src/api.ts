import { useState, useRef } from "react";
export interface Task {
  id: string;
  title: string;
  description: string;
  version: number;
  subtasks: { id: string; title: string; remaining_minutes: number }[];
}
export interface Block {
  subtask_id: string;
  start_at: string;
  end_at: string;
}
export interface Plan {
  id: string;
  status: string;
  blocks: Block[];
  added: Block[];
  removed: Block[];
  deficit_minutes: number;
  alternatives?: string[];
}
export interface Review {
  task_id: string;
  id: string;
  version: number;
  task_version: number;
  draft: string;
  valid: boolean;
  status: string;
  proposal?: { subtasks: { title: string; estimated_minutes: number }[] };
}
export interface Me {
  id: string;
  email: string;
  csrf_token: string;
}
export let csrf = "";
export function session(token: string) {
  csrf = token;
}
const messages: Record<string, string> = {
  UNAUTHORIZED: "Войдите в аккаунт. Проверьте почту и пароль.",
  OWNER_EXISTS: "Владелец уже зарегистрирован. Используйте вход.",
  INVALID_INPUT: "Проверьте введённые значения.",
  AI_UNAVAILABLE: "Сервис AI сейчас недоступен.",
  CONSENT_REQUIRED: "Разрешите отправку данных в AI в настройках.",
  INVALID_SOURCE: "Для анализа нужен текст задачи или успешно разобранный PDF.",
  VERSION_CONFLICT:
    "Данные изменились. Обновите страницу и повторите действие.",
  INVALID_PROPOSAL: "Проверьте названия и оценки подзадач.",
  NOT_FOUND: "Запись не найдена.",
};
export class Failure extends Error {
  constructor(
    public status: number,
    code: string,
  ) {
    super(messages[code] ?? `Запрос не выполнен (${status}, ${code}).`);
  }
}
export async function api<T>(
  path: string,
  method = "GET",
  body?: unknown,
  extra: Record<string, string> = {},
): Promise<T> {
  const headers: Record<string, string> = { ...extra };
  if (csrf && method !== "GET") headers["X-CSRF-Token"] = csrf;
  const data =
    body instanceof FormData
      ? body
      : body === undefined
        ? undefined
        : JSON.stringify(body);
  if (typeof data === "string") headers["Content-Type"] = "application/json";
  const res = await fetch("/v1/" + path, {
    method,
    headers,
    body: data,
    credentials: "same-origin",
    redirect: "error",
    cache: "no-store",
  });
  if (!res.ok) {
    if (res.status === 401 && csrf) {
      session("");
      window.dispatchEvent(new Event("session-ended"));
    }
    throw new Failure(res.status, (await res.json()).code);
  }
  return res.status === 204 ? (undefined as T) : res.json();
}
export const match = (version: number) => ({ "If-Match": `"${version}"` });
export function useAction() {
  const [error, setError] = useState(""),
    [busy, setBusy] = useState(false);
  const lock = useRef(false);
  async function run(fn: () => Promise<void>) {
    if (lock.current) return;
    lock.current = true;
    setBusy(true);
    setError("");
    try {
      await fn();
    } catch (e) {
      setError(
        e instanceof TypeError
          ? "Нет связи с сервером."
          : e instanceof Error
            ? e.message
            : "Не удалось выполнить действие.",
      );
    } finally {
      lock.current = false;
      setBusy(false);
    }
  }
  return { error, busy, run };
}
export const form = (e: React.FormEvent<HTMLFormElement>) => {
  e.preventDefault();
  return new FormData(e.currentTarget);
};
