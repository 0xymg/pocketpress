"""Verify production startup and recovery against a disposable local instance."""

import argparse
import base64
import http.client
import http.cookiejar
import io
import json
import os
from pathlib import Path
import secrets
import socket
import ssl
import subprocess
import tempfile
import threading
import time
import zipfile
from http.cookies import SimpleCookie
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.error import HTTPError, URLError
from urllib.request import HTTPSHandler, HTTPCookieProcessor, ProxyHandler, Request, build_opener


ROOT = Path(__file__).resolve().parents[1]
PNG = base64.b64decode(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFgAI/ScLbtAAAAABJRU5ErkJggg=="
)


def free_port():
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


def tls_proxy(directory, upstream):
    class Proxy(BaseHTTPRequestHandler):
        # The harness makes only small loopback GETs and POSTs.
        def relay(self):
            body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
            headers = {name: value for name, value in self.headers.items()
                       if name.lower() not in {"connection", "x-forwarded-for", "x-forwarded-proto"}}
            headers.update({"X-Forwarded-For": self.client_address[0], "X-Forwarded-Proto": "https"})
            conn = http.client.HTTPConnection("127.0.0.1", upstream, timeout=5)
            try:
                conn.request(self.command, self.path, body=body, headers=headers)
                response = conn.getresponse()
                payload = response.read()
                self.send_response(response.status)
                for name, value in response.getheaders():
                    if name.lower() not in {"connection", "transfer-encoding", "content-length"}:
                        self.send_header(name, value)
                self.send_header("Content-Length", str(len(payload)))
                self.end_headers()
                self.wfile.write(payload)
            finally:
                conn.close()

        do_GET = do_POST = relay

        def log_message(self, *_args):
            pass

    cert = directory / "cert.pem"
    key = directory / "key.pem"
    subprocess.run(
        ["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
         "-subj", "/CN=127.0.0.1", "-addext", "subjectAltName=IP:127.0.0.1",
         "-keyout", str(key), "-out", str(cert)],
        check=True, capture_output=True,
    )
    server = ThreadingHTTPServer(("127.0.0.1", 0), Proxy)
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    context.load_cert_chain(cert, key)
    server.socket = context.wrap_socket(server.socket, server_side=True)
    return server, ssl.create_default_context(cafile=str(cert))


class Deployment:
    def __init__(self, directory, binary, port, public_url):
        self.binary = binary
        self.process = None
        self.log = directory / "server.log"
        self.env = {key: value for key, value in os.environ.items()
                    if not key.startswith(("PP_", "COMPOSE_"))}
        self.env.update(
            PP_ENV="production", PP_PUBLIC_URL=public_url,
            PP_HTTP_ADDR=f"127.0.0.1:{port}", PP_HOST_PORT=str(port),
            PP_DATA_DIR=str(directory / "data"), PP_CORS_ORIGINS="https://website.example",
            PP_MAX_UPLOAD_MB="1",
        )
        project = "pocketpress-smoke-" + secrets.token_hex(5)
        override = directory / "compose.yml"
        override.write_text(f"services:\n  pocketpress:\n    image: {project}\n")
        env_file = directory / "compose.env"
        env_file.touch()
        self.compose = ["docker", "compose", "--project-name", project, "--env-file", str(env_file),
                        "-f", str(ROOT / "docker-compose.yml"), "-f", str(override)]

    def run(self, *args, **kwargs):
        command = [self.binary] if self.binary else self.compose + ["run", "--rm", "--no-deps", "-T", "pocketpress"]
        return subprocess.run(command + list(args), env=self.env, timeout=90, **kwargs)

    def start(self):
        if self.binary:
            with self.log.open("ab") as log:
                self.process = subprocess.Popen([self.binary, "serve"], env=self.env, stdout=log, stderr=log)
        else:
            subprocess.run(
                self.compose + ["up", "-d", "--force-recreate", "--wait", "--wait-timeout", "60"],
                env=self.env, check=True, timeout=90,
            )

    def stop(self):
        if self.binary:
            if self.process and self.process.poll() is None:
                self.process.terminate()
                try:
                    self.process.wait(timeout=15)
                except subprocess.TimeoutExpired:
                    self.process.kill()
                    self.process.wait()
            self.process = None
        else:
            subprocess.run(self.compose + ["stop", "pocketpress"], env=self.env, check=True, timeout=30)

    def diagnose(self):
        if self.binary:
            if self.log.exists():
                print(self.log.read_text())
        else:
            subprocess.run(self.compose + ["logs", "--tail", "60"], env=self.env, timeout=15)

    def cleanup(self):
        if self.binary:
            self.stop()
        else:
            subprocess.run(
                self.compose + ["down", "--volumes", "--remove-orphans", "--rmi", "all"],
                env=self.env, timeout=45,
            )


def verify(deployment, base, context, upstream):
    browser = build_opener(ProxyHandler({}), HTTPSHandler(context=context),
                           HTTPCookieProcessor(http.cookiejar.CookieJar()))

    def request(path, *, body=None, headers=None, status=200):
        if isinstance(body, dict):
            body = json.dumps(body).encode()
            headers = {"Content-Type": "application/json", **(headers or {})}
        try:
            response = browser.open(Request(base + path, data=body, headers=headers or {}), timeout=5)
        except HTTPError as error:
            response = error
        with response:
            assert response.status == status, f"{path}: expected {status}, got {response.status}"
            payload = response.read()
            if response.headers.get_content_type() == "application/json":
                payload = json.loads(payload)
            return payload, response.headers

    def ready():
        deadline = time.monotonic() + 35
        while True:
            try:
                with browser.open(f"http://127.0.0.1:{upstream}/healthz", timeout=2) as response:
                    assert json.load(response)["status"] == "ok"
                    break
            except URLError:
                if time.monotonic() >= deadline:
                    raise
                time.sleep(0.2)
        data, headers = request("/healthz")
        assert data["status"] == "ok"
        assert "max-age=" in headers.get("Strict-Transport-Security", "")

    if not deployment.binary:
        subprocess.run(deployment.compose + ["build"], env=deployment.env, check=True, timeout=900)
    missing = deployment.run("serve", capture_output=True, text=True)
    assert missing.returncode != 0, "startup accepted missing production secrets"
    for variable in ("PP_APP_SECRET", "PP_ENCRYPTION_KEY"):
        assert variable in missing.stderr, f"startup error did not name {variable}"
        deployment.env[variable] = secrets.token_hex(32)
    setup_code = secrets.token_hex(32)
    deployment.env["PP_SETUP_TOKEN"] = setup_code

    deployment.start()
    ready()
    admin = "/api/admin/v1"
    credentials = {"email": "owner@example.test", "password": secrets.token_urlsafe(24)}
    initialized, _ = request(admin + "/setup/status")
    assert not initialized["initialized"] and initialized["database"]["setup_token_required"]
    request(admin + "/backups", status=401)
    request(admin + "/setup/database/test", body={"database_driver": "sqlite"}, status=400)
    request(admin + "/setup/database/test", body={"database_driver": "sqlite", "database_setup_token": setup_code}, status=204)
    assert not request(admin + "/setup/status")[0]["initialized"]
    setup = {
        "owner_name": "Test Owner", "owner_email": credentials["email"],
        "password": credentials["password"], "site_name": "Smoke Blog",
        "site_url": "https://website.example", "timezone": "UTC",
    }
    request(admin + "/setup", body=setup, status=400)
    request(admin + "/setup", body={**setup, "database_setup_token": setup_code}, status=201)
    request(admin + "/setup/database/test", body={"database_driver": "sqlite"}, status=403)
    request(admin + "/auth/logout", body=b"", status=204)
    _, headers = request(admin + "/auth/login", body=credentials)
    cookie = SimpleCookie(headers["Set-Cookie"])["pp_session"]
    assert cookie["secure"] and cookie["httponly"] and cookie["samesite"] == "Lax"
    request(admin + "/auth/me")

    _, allowed = request("/api/v1/posts", headers={"Origin": "https://website.example"})
    _, blocked = request("/api/v1/posts", headers={"Origin": "https://other.example"})
    assert allowed.get("Access-Control-Allow-Origin") == "https://website.example"
    assert blocked.get("Access-Control-Allow-Origin") is None and "Origin" in blocked.get("Vary", "")

    request(admin + "/webhooks", body={
        "name": "Loopback webhook", "url": "https://127.0.0.1/receiver", "events": ["post.published"],
    }, status=400)
    multipart = (b'--smoke\r\nContent-Disposition: form-data; name="file"; filename="cover.png"\r\n'
                 b"Content-Type: image/png\r\n\r\n" + PNG + b"\r\n--smoke--\r\n")
    media_headers = {"Content-Type": "multipart/form-data; boundary=smoke"}
    oversized, _ = request(admin + "/media", body=multipart.replace(PNG, b"x" * (2 << 20)),
                           headers=media_headers, status=400)
    assert oversized["error"]["code"] == "validation_failed"
    assert "1 MB" in oversized["error"]["details"]["file"]
    result, _ = request(admin + "/media", body=multipart,
                        headers=media_headers, status=201)
    media = result["media"]
    post, _ = request(admin + "/posts", body={"title": "Smoke post", "slug": "smoke", "cover_image": media["id"]}, status=201)
    request("/api/v1/posts/smoke", status=404)
    request(admin + "/posts/" + post["post"]["id"] + "/publish", body=b"")
    public, _ = request("/api/v1/posts/smoke")
    assert public["data"]["cover_image"]["url"] == media["url"]

    if deployment.binary:
        deployment.stop()
    deployment.start()
    ready()
    request(admin + "/auth/me")
    request("/api/v1/posts/smoke")
    image, _ = request(media["url"])
    assert image == PNG
    created, _ = request(admin + "/backups", body={}, status=201)
    listed, _ = request(admin + "/backups")
    assert listed["can_create"] and created["name"] in [entry["name"] for entry in listed["archives"]]
    archive, headers = request(admin + "/backups/" + created["name"])
    assert headers.get_content_type() == "application/zip"
    assert headers.get("Content-Disposition", "").startswith("attachment;")
    assert headers.get("Cache-Control") == "no-store" and len(archive) == created["size"]
    with zipfile.ZipFile(io.BytesIO(archive)) as package:
        assert {"manifest.json", "pocketpress.db"} <= set(package.namelist())
        assert any(package.read(name) == PNG for name in package.namelist() if name.startswith("uploads/"))
    extra, _ = request(admin + "/posts", body={"title": "After backup"}, status=201)

    deployment.stop()
    data_dir = deployment.env["PP_DATA_DIR"] if deployment.binary else "/app/data"
    archive_path = f"{data_dir}/backups/{created['name']}"
    deployment.run("backup", "restore", archive_path, "--force", check=True)
    deployment.start()
    ready()
    request(admin + "/auth/me")
    request("/api/v1/posts/smoke")
    image, _ = request(media["url"])
    assert image == PNG
    request(admin + "/posts/" + extra["post"]["id"], status=404)
    for _ in range(5):
        request(admin + "/auth/login", body={"email": credentials["email"], "password": "wrong"}, status=401)
    _, throttled = request(admin + "/auth/login", body=credentials, status=429)
    assert int(throttled["Retry-After"]) > 0
    print("Production smoke passed: HTTPS auth, CORS, request limits, webhook restrictions, "
          "draft visibility, database setup, ZIP download, login throttling, persistence and backup restore.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    target = parser.add_mutually_exclusive_group(required=True)
    target.add_argument("--compose", action="store_true")
    target.add_argument("--binary", type=Path)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="pocketpress-production-") as temp:
        directory = Path(temp)
        port = free_port()
        proxy, context = tls_proxy(directory, port)
        base = f"https://127.0.0.1:{proxy.server_port}"
        deployment = Deployment(directory, str(args.binary.resolve()) if args.binary else None, port, base)
        worker = threading.Thread(target=proxy.serve_forever, daemon=True)
        worker.start()
        try:
            verify(deployment, base, context, port)
        except Exception:
            deployment.diagnose()
            raise
        finally:
            proxy.shutdown()
            proxy.server_close()
            deployment.cleanup()


if __name__ == "__main__":
    main()
