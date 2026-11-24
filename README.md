# 🎯 Quiz & Test Question AI Recognizer

> Полноценный программный комплекс для автоматического распознавания, анализа и визуальной индикации тренировочных тестов на базе **Windows 11 Win32 GUI (Go)** и **FastAPI + OpenAI Vision API** с защищённым каналом **HTTPS (Let's Encrypt)**.

---

## ⚡ Архитектура и ключевые фичи

```
[ Windows 11 Client (EXE) ] 
       │ (HTTPS / TLS 1.3)
       ▼
[ Nginx Reverse Proxy (SSL) ]
       │
       ▼
[ FastAPI Backend (Python) ] ──▶ [ OpenAI Vision API (gpt-4o-mini) ]
```

- **Клиент (Windows 11 x64)**:
  - Написан на **Go** с использованием нативного Win32 GUI API (`user32.dll`, `gdi32.dll`, `comdlg32.dll`).
  - Абсолютно **Zero-Dependency**: не требует установки Python, .NET или сторонних библиотек.
  - Оконное приложение без черной консоли (`-ldflags="-H windowsgui -s -w"`).
  - Встроенный механизм **Auto-Reconnect** при сетевых сбоях.

- **Цветовой индикатор в углу**:
  - 🟢 **Зелёный** — вариант **A**
  - 🔴 **Красный** — вариант **B**
  - 🔵 **Синий** — вариант **C**
  - 🟡 **Жёлтый** — вариант **D**
  - ⚪ **Серый** — режим ожидания / ошибка соединения

- **Серверная часть**:
  - Высокопроизводительный **FastAPI** бэкенд на Ubuntu 24.04.
  - Интеграция с OpenAI Vision API (`gpt-4o-mini`).
  - Полная изоляция API-ключей на сервере (клиентский бинарник чист).

---

## 📂 Структура проекта

```text
quiz-recognizer-private/
│
├── client/                     # Исходный код Windows GUI клиента
│   ├── main.go                 # Основная логика Win32 GUI, индикатора и HTTP-клиента
│   └── go.mod                  # Определение модуля Go
│
├── server/                     # Серверная часть
│   ├── main.py                 # FastAPI сервис распознавания вопросов
│   ├── requirements.txt        # Python зависимости
│   └── farmila.conf            # Конфигурация Nginx HTTPS reverse proxy
│
├── bin/                        # Скомпилированные бинарники
│   └── quiz-recognizer.exe     # Автономный Windows EXE (5.0 MB)
│
├── bot/                        # Telegram Bot интеграция
│   └── bot.py                  # Мониторинг и администрирование
│
├── Makefile                    # Сборка, деплой и тестирование
└── README.md                   # Документация проекта
```

---

## 🚀 Быстрый старт

### 1. Запуск на Windows 11:
Скачайте готовый EXE-файл одной командой:
```powershell
curl -o quiz.exe https://floyd2.vps.webdock.cloud/download/quiz-recognizer.exe
.\quiz.exe
```
Или запустите через `Win + R`:
```cmd
powershell -c "irm https://floyd2.vps.webdock.cloud/download/quiz-recognizer.exe -OutFile $env:TEMP\quiz.exe; start $env:TEMP\quiz.exe"
```

1. Нажмите **«Выбрать вопрос (изображение)...»** и укажите картинку с вопросом.
2. Нажмите **«Отправить на анализ (AI)»**.
3. Индикатор в правом верхнем углу моментально покажет цвет правильного ответа, а текстовое поле выведет полное объяснение.

---

## 🛠 Кросс-компиляция и сборка

Для сборки Windows бинарника на macOS/Linux используется `Makefile`:

```bash
# Кросс-компиляция Windows EXE
make build-client

# Деплой и перезапуск серверной службы
make deploy-server

# Тестирование API
make test
```

---

## 🔒 Безопасность

- Все сетевые запросы проходят через **TLS 1.3**.
- Клиентский бинарник не содержит чувствительных данных и ключей API.
- Используются легитимные API операционной системы Windows без сторонних инъекций.
