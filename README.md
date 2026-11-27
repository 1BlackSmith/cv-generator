# Folio CV

Высокопроизводительный сервис генерации резюме: React-интерфейс, Go API, Go MCP-сервер, PostgreSQL, HTML-to-PDF через пул Chromium и два S3 bucket-а.

## Архитектура

- `cmd/api` - HTTP API и раздача production frontend.
- `cmd/mcp` - stdio MCP-сервер с инструментом `generate_cv`.
- `internal/pdf` - ограниченная очередь и пул независимых Chromium workers.
- `internal/document` - безопасный HTML-шаблон, создаваемый один раз при старте.
- `internal/storage` - общий AWS SDK v2 клиент, S3 lifecycle и presigned URLs.
- `internal/parser` - разбор необработанного текста или Markdown без обращения к внешним сервисам.
- `internal/auth` - bcrypt passwords и серверные opaque sessions.
- `internal/database` - PostgreSQL migrations, users, sessions и templates metadata.
- `internal/templates` - загрузка, валидация и кеширование пользовательских шаблонов.

Каждый PDF worker повторно использует собственный Chromium и обрабатывает одно задание за раз. Размер очереди ограничен, поэтому при пиковых нагрузках сервис создаёт backpressure и не запускает неограниченное число браузеров.

## Требования

- Go 1.25+
- Node.js 22+
- Google Chrome или Chromium
- AWS S3 либо S3-совместимое хранилище
- PostgreSQL 15+

## Docker Compose

Полный локальный стек запускается одной командой:

```bash
docker compose up --build
```

Доступные сервисы:

- Folio: `http://localhost:3001`
- MinIO API: `http://localhost:9100`
- MinIO Console: `http://localhost:9101`
- PostgreSQL: `127.0.0.1:55432`, только с Docker-хоста

Compose автоматически создаёт buckets `resumes` и `templates`, применяет миграции и создаёт admin из переменных окружения. Значения по умолчанию предназначены только для локальной разработки:

```text
admin
change_me_admin_123
```

Перед внешним развёртыванием обязательно измените `ADMIN_PASSWORD`, `POSTGRES_PASSWORD`, `MINIO_ROOT_PASSWORD`, настройте reCAPTCHA, включите `COOKIE_SECURE=true` и используйте HTTPS.

### Деплой через GitHub Actions

Workflow [Deploy with Docker Compose](.github/workflows/deploy.yml) запускается после push в `main` или вручную для `main`. На self-hosted Linux x64 раннере он собирает React и Go в один Docker-образ с тегом коммита. Затем он останавливает и запускает контейнеры Compose, сохраняя тома PostgreSQL и MinIO, и проверяет API и главную страницу.

Раннеру нужны Docker, Docker Compose 2.24.4 или новее и файл `~/.config/cv-generator/compose.env` с правами `600`. Укажите в файле `POSTGRES_PASSWORD`, `MINIO_ROOT_PASSWORD` и `ADMIN_PASSWORD`. Для нового стека используйте разные случайные пароли, например сгенерированные `openssl rand -hex 24`. При переносе существующего стека используйте его текущие значения и то же имя Compose-проекта `cv-generator` для подключения его томов.

При деплое PostgreSQL доступен только внутри сети Compose. Folio (`127.0.0.1:3001`) и MinIO API (`127.0.0.1:9100`) доступны с Docker-хоста. Если Folio работает за обратным прокси, укажите его публичный адрес в `PDF_PUBLIC_BASE_URL`, например `https://folio.example.com`. Загрузки PDF будут идти через этот домен.

## Development

```bash
npm install
cp .env.example .env
npm run dev
```

Frontend: `http://localhost:5173`. Go API: `http://localhost:3001`.

## Production

```bash
npm run build
go build -trimpath -o folio-cv-api ./cmd/api
./folio-cv-api
```

Или собрать одиночный Docker image для подключения к внешним PostgreSQL и S3:

```bash
docker build -t folio-cv .
docker run --rm -p 3001:3001 --env-file .env folio-cv
```

## Производительность

```dotenv
PDF_WORKERS=4
PDF_QUEUE_SIZE=16
PDF_TIMEOUT=45s
SHUTDOWN_TIMEOUT=20s
CHROME_PATH=/usr/bin/google-chrome
```

`PDF_WORKERS` задаёт число независимых процессов Chromium. Значение следует подбирать по памяти: одному worker обычно требуется 100-250 МБ. Для горизонтального масштабирования запускайте несколько экземпляров API за балансировщиком, используя общий S3 bucket.

HTTP server настроен с ограничением request body 8 МБ, read/write/idle timeouts, graceful shutdown и повторно используемым S3 connection pool.

## MCP

Локальное подключение OpenCode настроено в `opencode.json`. Откройте OpenCode из корня репозитория:

```json
{
  "mcp": {
    "folio-cv": {
      "type": "local",
      "command": [
        "go",
        "run",
        "./cmd/mcp"
      ],
      "enabled": true
    }
  }
}
```

Минимальный вызов `generate_cv`:

```json
{
  "contentPath": "/absolute/path/to/resume.md",
  "photo": "/absolute/path/to/photo.jpg",
  "templateId": "optional-template-uuid"
}
```

Вместо `contentPath` можно передать исходный текст в `content`. Поддерживаются `locale: "ru" | "en"`, структурированный `cv` и опциональный локальный `outputPath`.

Ответ содержит `url`, `previewUrl`, `downloadUrl` и `expiresAt`. Ссылки действуют 24 часа.

Для выбора шаблона вызовите `list_templates` без аргументов. Он возвращает активные шаблоны из галереи Folio с полями `id`, `name`, `locale` и `isDefault`. Передайте `id` выбранного шаблона как `templateId` в `generate_cv`. Если поле опущено, используется шаблон по умолчанию. Каталог доступен через удалённый MCP и через stdio MCP при настроенном `DATABASE_URL`.

### Удалённый MCP

В профиле пользователя можно создать до пяти персональных токенов. Секрет показывается только один раз, хранится в PostgreSQL как SHA-256 hash и действует 90 дней по умолчанию. Streamable HTTP endpoint:

```text
https://your-folio.example/mcp
Authorization: Bearer folio_mcp_...
```

Пример OpenCode-конфигурации:

```json
{
  "mcp": {
    "folio-cv-remote": {
      "type": "remote",
      "url": "https://your-folio.example/mcp",
      "headers": {
        "Authorization": "Bearer {env:FOLIO_MCP_TOKEN}"
      },
      "enabled": true
    }
  }
}
```

Удалённый MCP принимает только inline `content`, структурированный `cv` и фото в data URI. Локальные `contentPath`, пути фото и `outputPath` доступны только stdio MCP, чтобы удалённый клиент не мог обращаться к файловой системе сервера.

## S3

```dotenv
S3_BUCKET=folio-cv
S3_TEMPLATES_BUCKET=folio-cv-templates
S3_REGION=us-east-1
S3_PREFIX=cv/
S3_TEMPLATES_PREFIX=templates/
S3_MANAGE_LIFECYCLE=true
AWS_ACCESS_KEY_ID=...
AWS_SECRET_ACCESS_KEY=...
```

Для S3-совместимого провайдера дополнительно задайте `S3_ENDPOINT` и при необходимости `S3_FORCE_PATH_STYLE=true`.

`PDF_PUBLIC_BASE_URL` включает выдачу PDF через Folio для веб-редактора и MCP. В этом режиме требуется внутренний `S3_ENDPOINT` с `S3_FORCE_PATH_STYLE=true`. Folio передаёт подписанный запрос к S3, где проверяются подпись и срок действия. При пустом `PDF_PUBLIC_BASE_URL` ссылки ведут напрямую в S3, используя `S3_PUBLIC_ENDPOINT`, если он настроен.

`S3_BUCKET` содержит временные PDF. При первой загрузке сервис добавляет lifecycle-правило `folio-cv-expire-after-one-day` для заданного префикса, сохраняя остальные правила. `S3_TEMPLATES_BUCKET` содержит постоянные HTML-шаблоны и не получает TTL.

Credentials должны разрешать `s3:GetLifecycleConfiguration`, `s3:PutLifecycleConfiguration`, `s3:PutObject`, `s3:GetObject` и `s3:DeleteObject` для соответствующих buckets.

Если lifecycle управляется инфраструктурой, установите `S3_MANAGE_LIFECYCLE=false` и настройте удаление объектов префикса `cv/` через один день самостоятельно.

## Пользователи и admin

Для регистрации и входа нужны ник и пароль. После регистрации сразу открывается редактор. Ник содержит от 1 до 40 символов, начинается с буквы или цифры и может включать латиницу, русские буквы, цифры, точку, дефис и подчёркивание. Регистр букв не учитывается. Пароль хранится как bcrypt-хеш. Случайный токен сессии передаётся в cookie с флагами `HttpOnly` и `SameSite=Lax`, а в PostgreSQL сохраняется его SHA-256-хеш.

При старте сервис устанавливает пароль администратора из `ADMIN_PASSWORD`. Если `ADMIN_NICK` задан, сервис использует указанный ник. При пустом `ADMIN_NICK` сервис сохраняет ник единственного существующего администратора, а в новой базе создаёт `admin`. Если администраторов несколько, укажите `ADMIN_NICK`. Admin UI позволяет загружать и удалять шаблоны. Default template удалить нельзя.

Миграция берёт часть прежнего адреса до `@`, заменяет группы недопустимых символов дефисом, убирает начальные знаки пунктуации и ограничивает результат 32 символами. При совпадении такой ник получает администратор или самый ранний аккаунт. При повторе ника, пустом результате или совпадении обычного аккаунта с зарезервированным ником `admin` назначается ник `user-<UUID без дефисов>`. Текущий ник виден в шапке редактора на широком экране или доступен по ID в таблице `users`. Миграция удаляет адреса аккаунтов и токены подтверждения, сохраняя ID пользователей, роли, хеши паролей, действующие сессии и MCP-токены.

Авторизованные пользователи могут открыть галерею шаблонов и увидеть каждый макет со своими текущими данными. Для этого UI использует `POST /api/templates/{id}/preview`; HTML отображается в sandboxed iframe и не кешируется. Кнопка загрузки нового шаблона в галерее доступна только admin.

## Защита от автоматизации

Google reCAPTCHA v3 проверяется на сервере для действий `register` и `login`: учитываются `action`, score, hostname и возраст challenge. Если оба ключа пусты, проверка отключена для локальной разработки.

```dotenv
RECAPTCHA_SITE_KEY=...
RECAPTCHA_SECRET_KEY=...
RECAPTCHA_MIN_SCORE=0.5
RECAPTCHA_ALLOWED_HOSTNAMES=your-folio.example
```

Web API ограничивается по IP, PDF endpoints дополнительно по user ID, MCP transport по IP и token ID, а `generate_cv` по user ID. При превышении HTTP-лимита возвращается `429` с `Retry-After`. Значения настраиваются переменными `RATE_*` из `.env.example`.

Встроенные лимиты хранятся в памяти одного процесса. Для нескольких реплик обязательны дополнительные общие лимиты на ingress/API gateway или Redis-based limiter. Приложение намеренно не доверяет `X-Forwarded-For`; edge должен применять IP-лимиты до проксирования.

## Формат шаблонов

Шаблон является HTML-файлом в синтаксисе Go `html/template`. Основные объекты:

```gotemplate
<h1>{{.Resume.Name}}</h1>
<p>{{.Resume.Position}}</p>
<h2>{{.Labels.Experience}}</h2>
{{range .Resume.Experience}}<strong>{{.Company}}</strong>{{end}}
```

Встроенный шаблон находится в `internal/document/template.html`. Дополнительные шаблоны можно загрузить из галереи под учётной записью администратора.

- `templates/two-page-ru.html` — компактный русский макет с разделом продолжения.
- `templates/two-page-spacious-ru.html` — русский макет с увеличенными отступами.
- `templates/editorial-en.html` — английский макет с фотографией в шапке, таблицей навыков и автоматическими переносами страниц.

При загрузке шаблон компилируется и проверяется на тестовых данных. Во время PDF-генерации CSP и Chrome DevTools блокируют scripts и все внешние HTTP-запросы.

## Проверка

```bash
npm test
npm run build
```
