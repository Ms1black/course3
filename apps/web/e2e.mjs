// Run on a fresh, disposable database. Only the provider's draft is seeded.
import { chromium } from "playwright-core";
import { execFileSync } from "node:child_process";
import assert from "node:assert/strict";
const origin = "https://localhost:" + (process.env.TEST_WEB_PORT ?? "8443");
const browser = await chromium.launch({
  executablePath: process.env.CHROMIUM_PATH,
  args: ["--ignore-certificate-errors"],
});
try {
  const context = await browser.newContext({
    ignoreHTTPSErrors: true,
    timezoneId: "UTC",
  });
  const page = await context.newPage();
  page.on("pageerror", (e) => console.error(e.message));
  const button = (name) => page.getByRole("button", { name, exact: true });
  const link = (name) => page.getByRole("link", { name, exact: true });
  const text = (s) => page.getByText(s, { exact: true }).waitFor();
  await page.goto(origin);
  await button("Первый запуск").click();
  await page.getByLabel("Почта").fill("web@example.test");
  await page.getByLabel("Пароль").fill("test-only-password-123");
  await button("Создать и войти").click();
  await link("Настройки").click();
  await button("Сохранить настройки").click();
  await text("Настройки сохранены.");
  await page.getByLabel(/Разрешаю отправку/).click();
  const tomorrow = (new Date().getUTCDay() + 1) % 7;
  for (const [i, label] of ["Вс", "Пн", "Вт", "Ср", "Чт", "Пт", "Сб"].entries())
    await page.getByLabel(label, { exact: true }).setChecked(i === tomorrow);
  await button("Добавить интервал").click();
  await text("Интервал добавлен.");
  await link("Задачи").click();
  await page.getByLabel("Название").fill("Подготовка");
  await page.getByLabel("Описание").fill("Прочитать главу");
  await button("Создать задачу").click();
  await page.getByRole("heading", { name: "Подготовка" }).waitFor();
  const task = page.url().split("/").pop();
  assert.match(task, /^[a-f0-9-]{36}$/);
  await page
    .getByLabel("PDF", { exact: true })
    .setInputFiles("../api/tests/testdata/text.pdf");
  await button("Загрузить и разобрать").click();
  if (process.env.LOCAL_NO_POPPLER) {
    await text("Запрос не выполнен (500, INTERNAL).");
    await page.reload();
  } else await text("Текст извлечён.");
  await button("Получить черновик AI").click();
  await text("Сервис AI сейчас недоступен.");
  const sql = `INSERT INTO ai_analyses(user_id,task_id,model_id,schema_version,status,result_json,consent_at) SELECT user_id,id,'fixture',1,'review','{"draft":"test"}',now() FROM tasks WHERE id='${task}' RETURNING id`;
  const args = ["-X", "-qAt", "-v", "ON_ERROR_STOP=1", "-c", sql];
  const aid = (
    process.env.TEST_DATABASE_URL
      ? execFileSync("psql", [process.env.TEST_DATABASE_URL, ...args])
      : execFileSync("docker", [
          "compose",
          "-f",
          "../../infrastructure/compose.yaml",
          "exec",
          "-T",
          "db",
          "psql",
          "-U",
          "y",
          "-d",
          "y",
          ...args,
        ])
  )
    .toString()
    .trim();
  assert.match(aid, /^[a-f0-9-]{36}$/);
  await page.goto(`${origin}/tasks/${task}?analysis=${aid}`);
  await page
    .getByLabel(/Подзадачи и оценки/)
    .fill(
      JSON.stringify({
        subtasks: [{ title: "Глава 1", estimated_minutes: 30 }],
      }),
    );
  await button("Сохранить правки").click();
  await button("Утвердить подзадачи").click();
  await text("Глава 1 · 30 мин");
  await link("Календарь").click();
  await button("Рассчитать план").click();
  await button("Утвердить план").click();
  await page.getByRole("heading", { name: "Утверждённый план" }).waitFor();
  const first = await page.evaluate(
    () => JSON.parse(localStorage.getItem("y.approved-plan.v1")).plan,
  );
  const start = first.blocks[0].start_at;
  await page.getByLabel("Занят с").fill(start.slice(0, 16));
  await page
    .getByLabel("до", { exact: true })
    .fill(new Date(Date.parse(start) + 3600000).toISOString().slice(0, 16));
  await button("Перепланировать").click();
  await button("Утвердить план").click();
  await page.waitForFunction(
    (id) =>
      JSON.parse(localStorage.getItem("y.approved-plan.v1")).plan.id !== id,
    first.id,
  );
  await page.evaluate(() => navigator.serviceWorker.ready);
  await context.setOffline(true);
  await page.reload();
  await text("Без сети. Сохранённый план доступен только для чтения.");
  assert.equal(await page.getByRole("button").count(), 0);
  assert.match(await page.locator("ol").innerText(), /Глава 1/);
  await context.setOffline(false);
  const secondTab = await context.newPage();
  await secondTab.goto(origin + "/calendar");
  await secondTab.getByRole("heading", {name: "Утверждённый план"}).waitFor();
  await button("Выйти").click();
  await secondTab.getByRole("button", {name: "Войти", exact: true}).waitFor();
  assert.equal(await secondTab.locator("ol").count(), 0);
  await button("Войти").waitFor();
  assert.equal(
    await page.evaluate(() => localStorage.getItem("y.approved-plan.v1")),
    null,
  );
  console.log("Web lifecycle passed");
} finally {
  await browser.close();
}
