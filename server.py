import argparse
import json
import os
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from time import perf_counter

from snake import DEFAULT_TAIL_WEIGHT, choose_move


class BattlesnakeHandler(BaseHTTPRequestHandler):
    tail_weight = DEFAULT_TAIL_WEIGHT

    def respond(self, status, payload):
        body = json.dumps(payload).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path == "/":
            self.respond(200, {"apiversion": "1", "color": "#426B49"})
        else:
            self.respond(404, {"error": "Unknown endpoint"})

    def do_POST(self):
        if self.path in ("/start", "/end"):
            self.respond(200, {})
            return
        if self.path != "/move":
            self.respond(404, {"error": "Unknown endpoint"})
            return

        received_at = perf_counter()
        try:
            length = int(self.headers.get("Content-Length", 0))
            if not 0 < length <= 1_000_000:
                raise ValueError("Invalid content length")
            payload = json.loads(self.rfile.read(length))
            move = choose_move(payload, received_at, tail_weight=self.tail_weight)
        except (ValueError, KeyError, IndexError, TypeError):
            self.respond(400, {"error": "Invalid Battlesnake request"})
            return
        self.respond(200, {"move": move})

    def log_request(self, code="-", size="-"):
        if self.path != "/move" or code != 200:
            super().log_request(code, size)


def main():
    parser = argparse.ArgumentParser(description="Run the Battlesnake HTTP service with `python server.py`.")
    parser.add_argument("--host", default="0.0.0.0")
    parser.add_argument("--port", type=int, default=os.environ.get("PORT", "8080"))
    parser.add_argument(
        "--tail-weight", type=float, default=os.environ.get("SNAKE_TAIL_WEIGHT", str(DEFAULT_TAIL_WEIGHT))
    )
    args = parser.parse_args()
    if not 0 <= args.tail_weight <= 10:
        parser.error("--tail-weight must be between 0 and 10")
    BattlesnakeHandler.tail_weight = args.tail_weight
    with ThreadingHTTPServer((args.host, args.port), BattlesnakeHandler) as server:
        print(f"Battlesnake listening on {args.host}:{server.server_port}", flush=True)
        try:
            server.serve_forever()
        except KeyboardInterrupt:
            pass


if __name__ == "__main__":
    main()
