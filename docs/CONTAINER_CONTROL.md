# Управление контейнером telemt

telemt-ui применяет часть изменений конфигурации без перезапуска (reload через
Control API), но параметры с `requires_restart` и явный перезапуск требуют
перезапустить контейнер `telemt`. Используется **вариант A**: контейнер
`telemt-ui` обращается к Docker Engine API через смонтированный `docker.sock` и перезапускает
соседний контейнер по имени.

## Как это работает

- `TELEMT_RESTART_MODE=docker` (по умолчанию) — включён Docker-клиент.
- `TELEMT_UI_DOCKER_SOCKET=/var/run/docker.sock` — путь к сокету.
- `TELEMT_CONTAINER_NAME=telemt` — имя контейнера, который перезапускается.
- `TELEMT_UI_TELEMT_RESTART_TIMEOUT=60s` — сколько ждать состояния `running` после
  перезапуска.
- Применение конфигурации: `POST /containers/{name}/restart?t=10`, затем опрос
  `GET /containers/{name}/json` до `Running && !Restarting` или таймаута.
- Если Docker-управление выключено (`sidecar`/`watcher` или пустые параметры),
  UI показывает предупреждение «перезапустите telemt вручную», а изменения
  конфигурации всё равно сохраняются.

В compose сервис `telemt-ui` получает:

```yaml
volumes:
  - /var/run/docker.sock:/var/run/docker.sock
group_add:
  - "${DOCKER_GID:-999}"
```

`DOCKER_GID` должен совпадать с группой сокета на хосте (`stat -c '%g' /var/run/docker.sock`).

## Безопасность: доступ к docker.sock = root на хосте

> **Важно.** Доступ к `/var/run/docker.sock` фактически даёт право запускать
> привилегированные контейнеры и монтировать любые каталоги хоста. Это эквивалент
> root-доступа. Не предоставляйте сокет недоверенным пользователям и сервисам.

Рекомендации:

1. **Отдельный пользователь/группа.** Запускайте контейнер `telemt-ui` от non-root
   пользователя и добавляйте только группу сокета (`group_add`), а не `--privileged`.
2. **Минимальные права.** В compose уже включены `cap_drop: ALL`,
   `no-new-privileges:true`, `read_only: true` и tmpfs. Не ослабляйте их.
3. **Ограничьте область.** Держите на хосте только контейнеры telemt и telemt-ui;
   не используйте один и тот же Docker daemon для чужих нагрузок.
4. **Rootless Docker / Podman.** Предпочтительны rootless Docker или Podman с
   сокетом пользователя (`$XDG_RUNTIME_DIR/docker.sock` или
   `$XDG_RUNTIME_DIR/podman/podman.sock`). Укажите путь в `TELEMT_UI_DOCKER_SOCKET`.
5. **Альтернативы без сокета:**
   - `TELEMT_RESTART_MODE=sidecar` — рядом с telemt работает sidecar, который
     слушает команды и перезапускает процесс;
   - `TELEMT_RESTART_MODE=watcher` — внешний watcher следит за файлом-триггером.
   В этих режимах UI не требует доступа к Docker API; перезапуск выполняет
   доверенный компонент на хосте.
6. **Аудит.** Каждый перезапуск и изменение конфигурации попадает в журнал аудита
   (`telemt.restart`, `telemt.config.update`). Проверяйте журнал регулярно.
7. **Сеть.** Панель по умолчанию доступна только из `TELEMT_UI_ALLOWED_CIDRS`.
   Не публикуйте её в интернет без reverse proxy, TLS и дополнительной защиты.

## Проверка

```bash
# группа сокета
stat -c '%g' /var/run/docker.sock

# права из контейнера telemt-ui
docker compose -f deploy/docker-compose.yml exec telemt-ui \
  sh -c 'wget -qO- --unix-socket /var/run/docker.sock http://localhost/version'

# состояние telemt через API
curl -s http://localhost:8080/api/telemt/status
```

Если в ответе `container_error` содержит «управление контейнером отключено»,
проверьте `TELEMT_RESTART_MODE` и переменные сокета/имени контейнера.

## Отказ от управления

Чтобы полностью запретить перезапуск из UI, установите
`TELEMT_RESTART_MODE=sidecar` (или `watcher`) и не монтируйте `docker.sock`.
Изменения конфигурации будут сохраняться, но применятся после ручного
перезапуска telemt.
