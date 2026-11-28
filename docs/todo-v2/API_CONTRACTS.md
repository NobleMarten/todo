# Todo 2.0 — API contracts

Новые предложения помечены **draft** до согласования. BE-01 реализован по прямому запросу OWNER; его статус отражён ниже. Для уже доступных маршрутов статус **implemented** означает подтверждение исходниками.

## Соглашения

- Текущий клиент использует JSON, same-origin cookie `todo_session`, `401 UNAUTHORIZED`, `404` для недоступного ресурса и ошибки `{"code":"…","message":"…"}`. Новые операции требуют сессии, кроме существующего входа.
- `Date` — календарная строка `YYYY-MM-DD`, `Instant` — RFC 3339 с offset, `Zone` — IANA. Интервалы полуоткрытые, конец строго позже старта. Сервер проверяет границы и соответствие зоне, включая DST. Длительности — целые минуты. `id` задач/проектов — положительный integer, ID новых непрозрачных ресурсов и ревизии — string.
- В блоках ниже `?` означает необязательное поле, `| null` — явное пустое значение. PATCH сохраняет отсутствующие поля. Ошибки для новых методов: 400 INVALID_INPUT, 401 UNAUTHORIZED, 404 NOT_FOUND, 409 CONFLICT (включая устаревшую версию), 500 INTERNAL_ERROR. Указанные значения — проекты кодов, текущие коды остаются за существующими маршрутами.
- Для изменяющих версионируемых операций проверять `revision` (или `base_revision`) в момент записи. Где требуется `Idempotency-Key`, повтор того же тела под тем же аккаунтом возвращает исходный результат, другое тело с тем же ключом получает 409. GET не мутирует данные. POST preview может выдавать токен предложения и не применяет его к задачам.

## Доступные маршруты

| Статус | Метод и endpoint | Назначение и форма |
|---|---|---|
| implemented | POST /tasks | `{title, project_id?, priority?, due_date?, scheduled_for?, repeat?, parent_id?}` → 201 Task. Например `{"title":"Разобрать конспект"}`. Проект и даты nullable; приоритет high/medium/low. Текущий API не принимает ключ идемпотентности |
| implemented | PATCH /tasks/{id} | Частичный Task PATCH → 200 Task. `{"scheduled_for":null}` очищает дату выполнения. `{"done":true}` завершает задачу; повтор состояния может вернуть 409. `updated_at` не служит precondition |
| implemented | GET /tasks?view=inbox&today=2026-11-27 | Чтение «Входящих» → `{items:Task[],total:integer}` |
| implemented | GET /day?date=2026-11-27, GET /day/suggestions, GET /day/week | День, кандидаты ручной сборки, неделя. Дата дня — `date`, старт недели — `from`; ответы в `frontend/src/api/types.ts` |
| implemented | POST /day/plan | `{"date":"2026-11-27","add":[12],"remove":[]}` → 204. Сохраняет календарные назначения |
| implemented | GET /stats/activity, GET /stats/summary | `from` и `to` — календарные границы; активность и существующее резюме |
| implemented | GET /auth/status, POST /auth/login, POST /auth/logout | Статус, `{login,password}` → `{login}` и cookie, выход → 204 |

## Настройки, длительность, расписание

**BE-01 · verified · GET/PATCH /day/settings.** Оба запроса требуют сессии и отвечают `200 Settings`. GET возвращает настройки владельца сессии. PATCH принимает обязательную строку `revision` из последнего GET/PATCH и хотя бы одно необязательное поле настроек. Пример сохранённого ответа:

```json
{"zone":"Europe/Moscow","windows":[{"weekday":5,"start":"09:00","end":"18:00"}],"default_minutes":30,"max_task_minutes":300,"break_minutes":10,"reserve_minutes":40,"revision":"1"}
```

- Для пользователя без записи GET возвращает `revision: "0"`, зону `APP_TZ`, `windows: []` и числовые значения из примера. GET не записывает данные.
- `weekday` — integer 1–7 по ISO. Начало и конец — локальные `HH:mm` в IANA-зоне пользователя, в пределах одних суток, начало строго раньше конца. Смежные окна допустимы. Сервер сортирует по дню и началу и отклоняет пересечения. Пустой массив закрывает всю неделю. Конкретные даты и переходы DST интерпретирует потребитель расписания.
- `default_minutes` — integer 1–1440. `max_task_minutes`, `break_minutes` и `reserve_minutes` — integer 0–1440. PATCH сохраняет отсутствующие свойства, принимает `[]` для очистки окон и отклоняет `null`. `Local` и неизвестные зоны отклоняются.
- `400 INVALID_BODY` для неверной структуры JSON, `400 INVALID_INPUT` для неверных значений/ревизии, `400 NOTHING_TO_UPDATE` при пустом изменении, `401 UNAUTHORIZED` без сессии, `409 CONFLICT` при устаревшей ревизии. Сравнение ревизии и запись атомарны. Повтор PATCH с уже использованной ревизией вернёт 409; перед повтором после обрыва перечитать настройки.
- Форма на «Сегодня» использует этот API. При конфликте сохраняет введённые значения и предлагает явно загрузить актуальные настройки.
- Пример PATCH для первого сохранения: `{"revision":"0","windows":[{"weekday":5,"start":"09:00","end":"18:00"}]}`.

**BE-02 · verified · расширение POST /tasks, GET/PATCH /tasks/{id}.** Существующие маршруты остаются точками входа. Task в ответе содержит `starts_at: Instant|null`, `duration_minutes: integer|null`, `pinned: boolean`, `exclude_from_auto_plan: boolean` и `revision: string`. Для старых задач начало и длительность пустые, оба флага выключены.

- Новые поля POST необязательны. PATCH новых полей требует текущей `revision`; отсутствие ключа сохраняет значение с учётом правил переноса ниже. `null` очищает начало или длительность. Длительность — целое 1–1440 минут. Сравнение ревизии и запись атомарны. Устаревшая ревизия возвращает `409 CONFLICT`.
- Если `scheduled_for` изменился и PATCH не передал новое начало, сервер очищает `starts_at` и снимает закрепление. Оценка длительности и дедлайн сохраняются. Новую дату и начало можно сохранить одним PATCH. Повтор передачи той же даты сам по себе время не очищает. PATCH только старых полей сохраняет совместимость с существующим клиентом. Те же правила сброса применяются при переносе и снятии даты через существующий POST /day/plan.
- Закрепление требует календарной даты выполнения, начала и явной длительности. Очистка любого из них снимает закрепление. Запрос закрепить неполный интервал возвращает `400 INVALID_INPUT`.
- `starts_at` передаётся как RFC 3339 с UTC-смещением. Сервер проверяет локальные дату, время и смещение в IANA-зоне BE-01: дата должна совпадать с `scheduled_for`; несуществующее локальное время возвращает `400 INVALID_INPUT`; при двусмысленном времени явно указанное действительное смещение выбирает нужный момент.
- Следующая повторяющаяся задача наследует `duration_minutes` и `exclude_from_auto_plan`. Её время начала пустое, закрепление выключено. Существующее правило сдвига календарных дат сохраняется. Завершение и создание копии фиксируются одной транзакцией.
- Все операции требуют сессии. Коды ошибок существующих маршрутов сохраняются. Новые невалидные временные значения возвращают `400 INVALID_INPUT`.

Пример PATCH даты и времени одной операцией:

```json
{"revision":"t1","scheduled_for":"2026-11-27","starts_at":"2026-11-27T10:00:00+03:00","duration_minutes":45,"pinned":true}
```

Карточка активной корневой задачи читает и обновляет время через это API. Часовой пояс берётся из BE-01. При повторяющемся часе форма предлагает выбор смещения, при пропущенном часе показывает ошибку. Ответ 409 сохраняет черновик до явной перезагрузки. Синтетический таймлайн остаётся отдельным dev-сценарием.

**BE-03 · draft · GET /day/schedule?date=Date.** Дата обязательна. Пример ответа и поля (arrays обязательны, пустые как []). Блоки несут `kind: task|event|free`, `id:string`, `start/end:Instant`, для task/event `title:string`, для task `task_id:integer,pinned:boolean`. `warnings` — массив машинных кодов. Используются только данные владельца.

```json
{"date":"2026-11-27","zone":"Europe/Moscow","revision":"r1","blocks":[{"kind":"free","id":"f1","start":"2026-11-27T09:00:00+03:00","end":"2026-11-27T10:00:00+03:00"}],"untimed_task_ids":[12],"task_minutes":0,"capacity_minutes":300,"warnings":[]}
```

**BE-03 · draft · POST /day/events, PATCH/DELETE /day/events/{id}.** Создание требует title и start/end, PATCH частичный с revision, удаление с текущей revision в If-Match. Создание требует Idempotency-Key. POST 201 / PATCH 200 → Event, DELETE 204. Пример Event:

```json
{"id":"e1","revision":"v1","title":"Лекция","start":"2026-11-27T10:00:00+03:00","end":"2026-11-27T11:30:00+03:00"}
```

## Preview, подтверждение, обзор

**BE-04/BE-06 · draft · POST /day/schedule/preview.** `{"date":"2026-11-27","mode":"remaining"}` с обязательными date и mode (full|remaining). Текущий момент определяет сервер. Ответ включает blocks в формате BE-03, причины размещения по task_id, unplaced с кодами причины, нагрузку и конфликтные коды. Preview допускает пустой план.

```json
{"id":"p1","base_revision":"r1","expires_at":"2026-11-27T12:20:00+03:00","blocks":[],"reasons":[],"unplaced":[{"task_id":12,"code":"NO_CAPACITY"}],"task_minutes":0,"capacity_minutes":0,"warnings":[]}
```

**BE-05 · draft · POST /day/schedule/confirm.** Обязательны preview_id, base_revision, массив edits и Idempotency-Key. Правка по task_id: `action:exclude|place`, при place обязательны start:Instant и pinned:boolean. Сервер валидирует все интервалы и неизменяемые блоки; 409 при истечении, смене версии или конфликте, UI обновляет preview с подтверждением пользователя. Ответ 200 Schedule (BE-03).

```json
{"preview_id":"p1","base_revision":"r1","edits":[{"task_id":12,"action":"exclude"}]}
```

**BE-06 · draft · GET /day/review?date=Date.** Обязательная дата; выдаёт массивы идентификаторов завершённых/незавершённых задач. Перенос отдельным явным действием через согласованную операцию задачи; при наличии интервала обновление даты и интервала атомарно.

```json
{"date":"2026-11-27","done_ids":[12],"unfinished_ids":[19]}
```

**BE-07 · draft · GET /stats/planning?from=Date&to=Date.** Обе границы включительные, порядок и максимальную длину периода проверяет сервер. Возвращает дни с оценочными, фактическими (nullable), доступными минутами, счётчиками выполненного и переносов; projects — та же статистика по project_id (null для Inbox).

```json
{"days":[{"date":"2026-11-27","planned_minutes":45,"actual_minutes":null,"capacity_minutes":300,"done":1,"postponed":0}],"projects":[]}
```

## Push, распознавание, календарь и iOS

**BE-08 · draft · GET/PATCH /day/notification-settings.** GET включает публичный VAPID-ключ, PATCH принимает изменённые настройки + revision; выдаёт полные настройки. Типы, переключатели, HH:mm в зоне пользователя, quiet_start/quiet_end nullable и задаются парой.

```json
{"revision":"n1","enabled":["morning","deadline"],"morning_at":"08:30","evening_at":"20:00","quiet_start":"22:00","quiet_end":"08:00","vapid_public_key":"public-key"}
```

**BE-08 · draft · POST /day/push-subscriptions, DELETE /day/push-subscriptions/{id}.** POST upsert собственного endpoint по ключу подписки, валидирует HTTPS, ключи непустые и соответствуют формату Web Push, expiration_time epoch ms или null. POST 200 `{"id":"ps1"}`; DELETE 204, повтор удаления собственного ID допустим. Не выдавать чужие endpoint/ключи.

```json
{"endpoint":"https://push.example/sub","expiration_time":null,"keys":{"p256dh":"encoded-public-key","auth":"encoded-auth-secret"}}
```

**BE-08 · draft · GET /day/morning-preview?date=Date.** Возвращает последний актуальный утренний Preview (BE-04) или `{"preview":null}`; по запросу план не применяется.

**BE-09 · draft · POST /tasks/parse.** Требует непустые text, today:Date и zone:Zone. Без записи. Выдаёт обязательные title, warnings:string[], опциональные project_id, priority, due_date, scheduled_for, starts_at и duration_minutes. Неоднозначность → предупреждение и отсутствие поля. Пример:

```json
{"text":"Повторить мьютексы завтра 45 мин","today":"2026-11-27","zone":"Europe/Moscow"}
```

```json
{"title":"Повторить мьютексы","scheduled_for":"2026-11-28","duration_minutes":45,"warnings":[]}
```

**BE-10 · draft · PUT /day/calendar-busy/{source_id}.** Кандидат контракта после выбора подхода. Владелец заменяет свой снимок одного источника за заданный полуоткрытый период. Обязательны from/to:Instant, revision:string, intervals (каждый start/end:Instant); блоки клипируются в период, названия не передаются. Возвращает новую ревизию; при конфликте 409. Удаление/отзыв — отдельное решение вместе с моделью источника.

```json
{"revision":"c1","from":"2026-11-27T00:00:00+03:00","to":"2026-11-28T00:00:00+03:00","intervals":[]}
```

Ответ `{"revision":"c2"}`.

**BE-11 · draft · iOS.** Кандидат — существующие `POST /auth/login`, `GET /auth/status`, `POST /auth/logout` и Schedule BE-03 по HTTPS. Проверить управление cookie/session в нативном приложении. Для интентов предложено расширить POST /tasks поддержкой Idempotency-Key и согласовать precondition на PATCH /tasks/{id}. Пример тела POST `{"title":"Разобрать конспект"}` → 201 Task. Новый маршрут авторизации потребуется только при подтверждённом ограничении.
