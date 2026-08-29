import argparse
import datetime
import io
import json
import os
import random
import sqlite3
import sys
import time
from PIL import Image, ImageDraw


def generate_jpeg_bytes(width, height, color):
    image = Image.new("RGB", (width, height), color=color)
    draw = ImageDraw.Draw(image)
    # draw random circles
    for _ in range(25):
        radius = random.randint(4, max(5, min(width, height) // 8))
        cx = random.randint(0, width)
        cy = random.randint(0, height)
        circle_color = (
            random.randint(0, 255),
            random.randint(0, 255),
            random.randint(0, 255),
        )
        bbox = [cx - radius, cy - radius, cx + radius, cy + radius]
        draw.ellipse(bbox, fill=circle_color)
    output = io.BytesIO()
    image.save(output, format="JPEG", quality=85)
    return output.getvalue()


def ensure_sqlite_schema(conn):
    conn.execute("""
        CREATE TABLE IF NOT EXISTS buckets (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            name TEXT NOT NULL UNIQUE
        )
        """)
    conn.execute("""
        CREATE TABLE IF NOT EXISTS ctypes (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            ctype TEXT NOT NULL UNIQUE
        )
        """)
    conn.execute("""
        CREATE TABLE IF NOT EXISTS records (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            bucket_id INTEGER NOT NULL,
            ts INTEGER NOT NULL,
            filename TEXT NOT NULL,
            size INTEGER NOT NULL,
            ctype_id INTEGER,
            FOREIGN KEY (bucket_id) REFERENCES buckets(id),
            FOREIGN KEY (ctype_id) REFERENCES ctypes(id)
        )
        """)
    conn.commit()


def get_or_create_ctype(conn, ctype):
    cursor = conn.cursor()
    cursor.execute("SELECT id FROM ctypes WHERE name = ?", (ctype,))
    row = cursor.fetchone()
    if row:
        return row[0]
    cursor.execute("INSERT INTO ctypes (name) VALUES (?)", (ctype,))
    conn.commit()
    return cursor.lastrowid


def get_or_create_bucket(conn, name):
    cursor = conn.cursor()
    cursor.execute("SELECT id FROM buckets WHERE name = ?", (name,))
    row = cursor.fetchone()
    if row:
        return row[0]
    cursor.execute("INSERT INTO buckets (name) VALUES (?)", (name,))
    conn.commit()
    return cursor.lastrowid


def parse_args():
    parser = argparse.ArgumentParser(
        description="Seed putget database and filestore with synthetic JPEG records",
    )
    parser.add_argument(
        "--config",
        default="putget.json",
        help="path to configuration file",
    )
    parser.add_argument(
        "-N",
        "--unique-files",
        type=int,
        default=5,
        help="number of distinct jpeg payloads to generate",
    )
    parser.add_argument(
        "-M",
        "--total-records",
        type=int,
        default=200,
        help="total number of records to generate across buckets",
    )
    parser.add_argument(
        "-B",
        "--buckets-count",
        type=int,
        default=3,
        help="number of buckets to distribute records to",
    )
    parser.add_argument(
        "--bucket-prefix",
        default="bucket",
        help="prefix for generated bucket names",
    )
    parser.add_argument(
        "-K",
        "--days",
        type=float,
        default=7.0,
        help="days in the past for the start timestamp",
    )
    parser.add_argument(
        "-W",
        "--width",
        type=int,
        default=320,
        help="image width in pixels",
    )
    parser.add_argument(
        "-H",
        "--height",
        type=int,
        default=240,
        help="image height in pixels",
    )
    return parser.parse_args()


def main():
    args = parse_args()

    if not os.path.exists(args.config):
        sys.exit(f"error: config file not found: {args.config}")

    with open(args.config, "r", encoding="utf-8") as f:
        cfg = json.load(f)

    db_path = cfg.get("db", {}).get("path", "./putget.files/putget.sqlite")
    file_root = cfg.get("fileStore", {}).get("root", "./putget.files")
    date_format = cfg.get("fileStore", {}).get("dateDirFormat", "2006.01.02")

    python_date_format = (
        date_format.replace("2006", "%Y").replace("01", "%m").replace("02", "%d")
    )

    os.makedirs(os.path.dirname(os.path.abspath(db_path)), exist_ok=True)
    os.makedirs(os.path.abspath(file_root), exist_ok=True)

    print(
        f"generating {args.unique_files} distinct JPEG payloads ({args.width}x{args.height}) ..."
    )
    payload_pool = []
    for _ in range(args.unique_files):
        rnd_color = (
            random.randint(0, 255),
            random.randint(0, 255),
            random.randint(0, 255),
        )
        payload_pool.append(generate_jpeg_bytes(args.width, args.height, rnd_color))

    bucket_names = [f"{args.bucket_prefix}_{i+1}" for i in range(args.buckets_count)]

    conn = sqlite3.connect(db_path)
    ensure_sqlite_schema(conn)

    ctype_id = get_or_create_ctype(conn, "image/jpeg")
    bucket_map = {bname: get_or_create_bucket(conn, bname) for bname in bucket_names}

    now_ts = int(time.time())
    start_ts = now_ts - int(args.days * 86400)
    if start_ts >= now_ts:
        start_ts = now_ts - 86400

    step = (now_ts - start_ts) / max(args.total_records, 1)

    print(f"inserting {args.total_records} records into {len(bucket_names)} buckets...")
    inserted = 0

    for i in range(args.total_records):
        ts = int(start_ts + i * step)
        bname = random.choice(bucket_names)
        bucket_id = bucket_map[bname]
        data = random.choice(payload_pool)

        dt = datetime.datetime.fromtimestamp(ts, tz=datetime.timezone.utc)
        date_subdir = dt.strftime(python_date_format) if python_date_format else ""

        rel_dir = os.path.join(bname, date_subdir) if date_subdir else bname
        rel_filename = os.path.join(rel_dir, str(ts))

        abs_dir = os.path.join(file_root, rel_dir)
        abs_file = os.path.join(file_root, rel_filename)

        os.makedirs(abs_dir, exist_ok=True)
        with open(abs_file, "wb") as f:
            f.write(data)

        conn.execute(
            """
            INSERT INTO records (bucket_id, ts, filename, size, ctype_id)
            VALUES (?, ?, ?, ?, ?)
            """,
            (bucket_id, ts, rel_filename, len(data), ctype_id),
        )
        inserted += 1

    conn.commit()
    conn.close()

    print(f"done: {inserted=}, `{db_path=}` `{file_root=}`")


if __name__ == "__main__":
    main()
