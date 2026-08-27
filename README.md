# Git Saver

Невелика Go CLI-утиліта, яка клонує всі проєкти GitLab-групи та її підгруп і оновлює вже клоновані репозиторії.

Для групи `https://gitlab.foodtech.team/products/ai` типовий результат буде таким:

```text
~/RiderProjects/ai/project-one
~/RiderProjects/ai/subgroup/project-two
```

## Збірка

```bash
go build -o git-saver .
```

## Використання

Для приватної групи створи GitLab Personal Access Token із правами `read_api` та `read_repository`:

```bash
export GITLAB_TOKEN='glpat-...'
./git-saver https://gitlab.foodtech.team/products/ai
```

Якщо `GITLAB_TOKEN` заданий, репозиторії автоматично клонуються через HTTPS. Токен не записується ані в URL, ані в Git-конфіг. Без токена утиліта використовує SSH.

Інша директорія:

```bash
./git-saver -dest ~/Work https://gitlab.foodtech.team/products/ai
```

Протокол також можна вказати явно:

```bash
./git-saver -protocol https https://gitlab.foodtech.team/products/ai
# або
./git-saver -protocol ssh https://gitlab.foodtech.team/products/ai
```

Вже наявні репозиторії оновлюються через `git pull --ff-only`. Щоб їх лише пропускати:

```bash
./git-saver -update=false https://gitlab.foodtech.team/products/ai
```

## Реліз

Щоб GitHub Actions протестував проєкт, зібрав архіви для Linux, macOS і
Windows та створив GitHub Release, створи й запуш тег версії:

```bash
git tag v1.0.0
git push origin v1.0.0
```
