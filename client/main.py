import json
import os
import uuid
import urllib.request


BASE_URL = "http://localhost:8080"


def post_message(chat_id: int, text: str, base_url: str = BASE_URL) -> dict:
    url = f"{base_url}/PostMessage"
    payload = json.dumps({"chat_id": chat_id, "text": text}).encode("utf-8")
    req = urllib.request.Request(
        url,
        data=payload,
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    with urllib.request.urlopen(req) as resp:
        return json.loads(resp.read().decode("utf-8"))


def post_photo(chat_id: int, photo_path: str, base_url: str = BASE_URL) -> dict:
    url = f"{base_url}/PostPhoto"
    boundary = f"----PythonClientBoundary{uuid.uuid4().hex}"
    filename = os.path.basename(photo_path)

    with open(photo_path, "rb") as f:
        photo_bytes = f.read()

    body = bytearray()
    body.extend(f"--{boundary}\r\n".encode())
    body.extend(b'Content-Disposition: form-data; name="chat_id"\r\n\r\n')
    body.extend(str(chat_id).encode())
    body.extend(b"\r\n")
    body.extend(f"--{boundary}\r\n".encode())
    body.extend(
        f'Content-Disposition: form-data; name="photo"; filename="{filename}"\r\n'.encode()
    )
    body.extend(b"Content-Type: application/octet-stream\r\n\r\n")
    body.extend(photo_bytes)
    body.extend(b"\r\n")
    body.extend(f"--{boundary}--\r\n".encode())

    req = urllib.request.Request(
        url,
        data=bytes(body),
        headers={"Content-Type": f"multipart/form-data; boundary={boundary}"},
        method="POST",
    )
    with urllib.request.urlopen(req) as resp:
        return json.loads(resp.read().decode("utf-8"))


def get_unread_messages(chat_id: int, base_url: str = BASE_URL) -> dict:
    url = f"{base_url}/GetUnreadMessages"
    payload = json.dumps({"chat_id": chat_id}).encode("utf-8")
    req = urllib.request.Request(
        url,
        data=payload,
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    with urllib.request.urlopen(req) as resp:
        result = json.loads(resp.read().decode("utf-8"))

    for msg in result.get("messages", []):
        print(f"[{msg.get('chat_id')}] {msg.get('text')}")

    return result

my_id = 1657283024
mira_id = 5081716116
#get_unread_messages(mira_id)
#post_message(mira_id, "Эйнал")
#post_photo(mira_id, "test.jpg")