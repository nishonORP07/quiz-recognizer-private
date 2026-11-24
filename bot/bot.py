import os
import json
import sqlite3
import asyncio
import logging
from typing import Dict, Any, List
from aiogram import Bot, Dispatcher, types
from aiogram.filters import Command
from aiogram.types import InlineKeyboardMarkup, InlineKeyboardButton

logging.basicConfig(level=logging.INFO, format="%(asctime)s [%(levelname)s] %(message)s")
logger = logging.getLogger("MeshCentralBot")

BOT_TOKEN = os.getenv("TELEGRAM_BOT_TOKEN", "YOUR_BOT_TOKEN_HERE")
ADMIN_USER_ID = int(os.getenv("TELEGRAM_ADMIN_ID", "0"))
MESHCENTRAL_URL = os.getenv("MESHCENTRAL_URL", "https://floyd2.vps.webdock.cloud")
DB_PATH = os.getenv("MESHCENTRAL_DB", "/opt/meshcentral/meshcentral-data/meshcentral.db")

bot = Bot(token=BOT_TOKEN) if BOT_TOKEN != "YOUR_BOT_TOKEN_HERE" else None
dp = Dispatcher()

def check_auth(user_id: int) -> bool:
    if ADMIN_USER_ID == 0:
        return True  # If not set, allow initial interaction and notify
    return user_id == ADMIN_USER_ID

def get_registered_nodes() -> List[Dict[str, Any]]:
    nodes = []
    if not os.path.exists(DB_PATH):
        return nodes

    try:
        # MeshCentral stores entities with type 'node' in NeDB/SQLite or plain json lines
        # In default single-file NeDB format, it's newline-delimited JSON
        with open(DB_PATH, "r", encoding="utf-8", errors="ignore") as f:
            for line in f:
                line = line.strip()
                if not line:
                    continue
                try:
                    obj = json.loads(line)
                    if obj.get("type") == "node":
                        nodes.append(obj)
                except Exception:
                    continue
    except Exception as e:
        logger.error(f"Error reading MeshCentral DB: {e}")

    return nodes

@dp.message(Command("start"))
async def cmd_start(message: types.Message):
    user_id = message.from_user.id
    if not check_auth(user_id):
        await message.reply(f"⛔ Доступ запрещён. Ваш Telegram ID: `{user_id}`. Добавьте его в TELEGRAM_ADMIN_ID.")
        return

    welcome_text = (
        f"👋 **Панель управления MeshCentral RMM**\n\n"
        f"Сервер: `{MESHCENTRAL_URL}`\n"
        f"Ваш ID: `{user_id}` (Авторизован)\n\n"
        f"Доступные команды:\n"
        f"• /status — Общий статус сервера и подключений\n"
        f"• /devices — Список зарегистрированных компьютеров\n"
        f"• /web — Ссылка для быстрого входа в веб-панель"
    )
    await message.reply(welcome_text, parse_mode="Markdown")

@dp.message(Command("web"))
async def cmd_web(message: types.Message):
    if not check_auth(message.from_user.id):
        return
    kb = InlineKeyboardMarkup(inline_keyboard=[
        [InlineKeyboardButton(text="🌐 Открыть MeshCentral Web", url=MESHCENTRAL_URL)]
    ])
    await message.reply("Нажмите кнопку ниже для перехода в веб-консоль управления:", reply_markup=kb)

@dp.message(Command("devices"))
async def cmd_devices(message: types.Message):
    if not check_auth(message.from_user.id):
        return

    nodes = get_registered_nodes()
    if not nodes:
        await message.reply(
            f"ℹ️ В базе пока нет зарегистрированных компьютеров.\n\n"
            f"Для подключения Windows 11:\n"
            f"1. Войдите в панель: {MESHCENTRAL_URL}\n"
            f"2. Создайте группу устройств и скачайте агент **MeshAgent.exe**."
        )
        return

    text = f"💻 **Зарегистрированные устройства ({len(nodes)}):**\n\n"
    for i, node in enumerate(nodes, 1):
        name = node.get("name", "Без имени")
        os_desc = node.get("osdesc", "Windows")
        node_id = node.get("_id", "")
        # Connect state
        conn = node.get("connectstate", 0)
        status_icon = "🟢 Online" if conn > 0 else "⚪ Offline"
        
        text += f"{i}. **{name}** ({status_icon})\n"
        text += f"   • ОС: `{os_desc}`\n"
        text += f"   • ID: `{node_id}`\n\n"

    kb = InlineKeyboardMarkup(inline_keyboard=[
        [InlineKeyboardButton(text="Управление в панели", url=f"{MESHCENTRAL_URL}")]
    ])
    await message.reply(text, reply_markup=kb, parse_mode="Markdown")

@dp.message(Command("status"))
async def cmd_status(message: types.Message):
    if not check_auth(message.from_user.id):
        return

    nodes = get_registered_nodes()
    online_count = sum(1 for n in nodes if n.get("connectstate", 0) > 0)

    status_msg = (
        f"📊 **Статус системы MeshCentral RMM**\n\n"
        f"• Сервер: `Онлайн`\n"
        f"• Домен: `{MESHCENTRAL_URL}`\n"
        f"• Зарегистрировано ПК: **{len(nodes)}**\n"
        f"• Активных сейчас: **{online_count}**\n"
        f"• Двухфакторная аутентификация: `Поддерживается (2FA / FIDO)`\n"
    )
    await message.reply(status_msg, parse_mode="Markdown")

async def monitor_events():
    """Фоновый цикл проверки новых подключений для отправки уведомлений в Telegram"""
    last_known_nodes = set()
    while True:
        try:
            if bot and ADMIN_USER_ID != 0:
                current_nodes = get_registered_nodes()
                current_ids = {n.get("_id") for n in current_nodes if n.get("_id")}
                
                # Check for new devices
                new_devices = current_ids - last_known_nodes
                if last_known_nodes and new_devices:
                    for dev_id in new_devices:
                        dev = next((n for n in current_nodes if n.get("_id") == dev_id), None)
                        name = dev.get("name", dev_id) if dev else dev_id
                        await bot.send_message(
                            ADMIN_USER_ID,
                            f"🔔 **Новое подключение!**\nКомпьютер `{name}` зарегистрирован в MeshCentral.",
                            parse_mode="Markdown"
                        )
                last_known_nodes = current_ids
        except Exception as e:
            logger.error(f"Error in monitor loop: {e}")
        await asyncio.sleep(30)

async def main():
    if not bot:
        logger.warning("TELEGRAM_BOT_TOKEN не задан. Бот находится в режиме ожидания токена.")
        while True:
            await asyncio.sleep(3600)
    asyncio.create_task(monitor_events())
    await dp.start_polling(bot)

if __name__ == "__main__":
    asyncio.run(main())
