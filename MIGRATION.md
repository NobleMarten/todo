# Переезд todo с systemd на Docker

Хостовый nginx остаётся фронт-прокси (TLS не трогаем), контейнер слушает :8090.
Старый systemd-бэкенд НЕ гасим до конца — откат должен оставаться в один шаг.

## 0. Разведка (ничего не меняет)

```bash
ssh root@95.85.252.88
systemctl list-units --type=service | grep -i todo    # точное имя юнита
systemctl cat <юнит> | grep -E 'ExecStart|WorkingDirectory'
ls -la /путь/к/todo/.envlocal                          # config.Load читает ЕГО первым
systemctl cat <todo-api.service> | grep -E 'ExecStart|WorkingDirectory'
ls -la ./todo/.envlocal
systemctl cat <юнит> | grep -E 'Environment|EnvironmentFile'
sudo -u postgres psql -l                               # имя базы и владелец
docker --version || echo "docker не установлен"
ls /etc/nginx/sites-enabled/                           # где конфиг сайта
```

Выписать: имя юнита, путь проекта, имя базы и её владельца.

Старый пароль НЕ нужен: контейнерная база создаётся с нуля, пароль для неё
придумываешь новый. Совпасть должны только имя юзера и имя базы — иначе
дамп упрётся в права на объекты.

## 1. Бэкап базы — ДО всего остального

```bash
# через системного пользователя postgres — пароль не спросит (peer auth)
sudo -u postgres pg_dump -d todo_vps_db  --clean --if-exists \
     -f /tmp/todo-backup-$(date +%F).sql
sudo chown $USER /tmp/todo-backup-*.sql
ls -lh /tmp/todo-backup-*.sql     # убедиться, что не пустой
grep -c 'INSERT\|COPY' /tmp/todo-backup-*.sql   # и что там есть данные
```
todo_vps_db     | todo_user
## 2. Подтянуть код

```bash
git pull origin main
```

## 3. Дописать в серверный .env

`.env` в git не лежит, `git pull` его не перезапишет. Добавить:

```
POSTGRES_USER=<владелец базы, из psql -l>
POSTGRES_PASSWORD=<любой новый, придумать>
POSTGRES_DB=<имя базы, из psql -l>

API_PORT=8082        # НЕ 8080 — его пока занимает systemd-бэкенд
FRONTEND_PORT=8090
DB_PORT=5433         # НЕ 5432 — его занимает хостовый Postgres
VITE_API_URL=
```

ВАЖНО: пароль должен попасть в .env ДО первого `up`. Postgres читает
POSTGRES_PASSWORD только при инициализации пустого тома; поменять потом,
не пересоздавая том, нельзя (напоролись на это локально).

## 4. Поднять стек (старый пока жив)

```bash
docker compose up -d --build
docker compose ps                 # db и backend должны стать healthy
docker compose logs backend | tail
```

## 5. Залить дамп в контейнерную базу

init.sql создаст пустую таблицу, дамп с `--clean` её заменит на боевую.

```bash
docker compose exec -T db psql -U <POSTGRES_USER> -d <POSTGRES_DB> \
    < /tmp/todo-backup-*.sql
curl -s localhost:8082/todos | head -c 300      # данные на месте?
curl -s localhost:8090/todos | head -c 300      # через nginx контейнера
```

Если тут пусто или ошибка — СТОП, systemd ещё работает, ничего не потеряно.

## 6. Переключить хостовый nginx на контейнер

В конфиге сайта заменить отдачу статики из /var/www/todo-frontend и
проксирование на старый бэкенд одним блоком:

```nginx
location / {
    proxy_pass http://127.0.0.1:8090;
    proxy_http_version 1.1;
    proxy_set_header Host              $host;
    proxy_set_header X-Real-IP         $remote_addr;
    proxy_set_header X-Forwarded-For   $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

```bash
nginx -t && systemctl reload nginx
```

Проверить сайт в браузере. Не ок → вернуть старый конфиг, reload, откат готов.

## 7. Погасить systemd — только когда всё проверено

```bash
systemctl stop <юнит>
systemctl disable <юнит>
```

Опционально: освободив 8080, можно вернуть `API_PORT=8080` в .env
и сделать `docker compose up -d`.

## Откат на любом шаге

```bash
docker compose down              # том с данными остаётся
systemctl start <юнит>
# вернуть прежний конфиг nginx + systemctl reload nginx
```

## Обновления после переезда

```bash
cd /путь/к/todo && git pull && docker compose up -d --build
```
