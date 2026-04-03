import base64
import json
import os
import urllib.error
import urllib.request
from typing import Optional


def _mime_for_path(photo_path: str) -> str:
    ext = os.path.splitext(photo_path)[1].lower()
    return {
        ".jpg": "image/jpeg",
        ".jpeg": "image/jpeg",
        ".png": "image/png",
        ".webp": "image/webp",
        ".gif": "image/gif",
    }.get(ext, "image/jpeg")


def deepseek_photo_prompt(
    photo_path: str,
    prompt: str,
    *,
    api_key: Optional[str] = None,
    base_url: str = "https://api.deepseek.com/v1",
    model: Optional[str] = None,
) -> str:
    """
    Отправляет файл изображения и текстовый промпт в DeepSeek Chat Completions API,
    затем выводит ответ модели в консоль и возвращает текст ответа.

    Ключ API: переменная окружения DEEPSEEK_API_KEY или аргумент api_key.
    Модель: переменная окружения DEEPSEEK_MODEL или аргумент model (по умолчанию deepseek-chat).

    Формат запроса совместим с OpenAI: user.content — массив из text и image_url (data URL).
    """
    key = (api_key or os.environ.get("DEEPSEEK_API_KEY", "")).strip()
    if not key:
        raise ValueError("Задайте DEEPSEEK_API_KEY или передайте api_key=...")

    m = (model or os.environ.get("DEEPSEEK_MODEL", "deepseek-chat")).strip()

    with open(photo_path, "rb") as f:
        b64 = base64.b64encode(f.read()).decode("ascii")
    mime = _mime_for_path(photo_path)
    data_url = f"data:{mime};base64,{b64}"

    payload = {
        "model": m,
        "messages": [
            {
                "role": "user",
                "content": [
                    {"type": "text", "text": prompt},
                ],
            }
        ],
        "stream": False,
    }

    def send(bu: str) -> str:
        url = bu.rstrip("/") + "/chat/completions"
        body = json.dumps(payload).encode("utf-8")
        req = urllib.request.Request(
            url,
            data=body,
            headers={
                "Authorization": f"Bearer {key}",
                "Content-Type": "application/json",
            },
            method="POST",
        )
        with urllib.request.urlopen(req, timeout=120) as resp:
            return resp.read().decode("utf-8")

    try:
        raw = send(base_url)
    except urllib.error.HTTPError as e:
        err_body = e.read().decode("utf-8", errors="replace")
        # Иногда multipart/multimodal поддержка проявляется только на OpenAI-совместимом base URL `/v1`.
        # Если мы попали в схему без image_url, пробуем второй base_url.
        if (
            e.code == 400
            and ("unknown variant `image_url`" in err_body or "expected `text`" in err_body)
            and "/v1" not in base_url
        ):
            retry_url = base_url.rstrip("/") + "/v1"
            raw = send(retry_url)
        else:
            raise RuntimeError(f"DeepSeek HTTP {e.code}: {err_body}") from e

    data = json.loads(raw)
    choices = data.get("choices") or []
    if not choices:
        raise RuntimeError(f"Неожиданный ответ API: {raw[:2000]}")

    msg = choices[0].get("message") or {}
    text = msg.get("content") or ""
    reasoning = msg.get("reasoning_content") or ""

    if reasoning:
        print(reasoning)
    print(text)

    return text if text else reasoning

deepseek_photo_prompt("test.jpg", "из натуральных чисел от 1 до 500 случайно выбирается одно. какова вероятность того, что оно делится на 3, но не делится на 12", api_key="sk-2d132e8626414fd2bee0ec7726694003")