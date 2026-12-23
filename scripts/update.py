#!/usr/bin/env python3
"""update.py [tag ...]: a database made by an older version, opened by this one.

Each tag (the newest before this version by default) is built as it was. Its demo company is filled, and a file
moved in as Setup's Import does. This version then opens the data: its changes to the tables run once,
every table holds the rows it held, the tables are as a new install's, and the file is sound. Then the copy saved before is put back, and
the older version opens it as it was. KEEP=folder leaves the updated data there, for the specs:

    KEEP=/tmp/updated scripts/update.py v0.9.6 && CRM_DATA=/tmp/updated GATE=e2e scripts/gate.sh

It needs git, Go and Python 3. CRM_PORT (8046) is the port it runs them on, one at a time.
"""
import json, os, pathlib, re, shutil, sqlite3, subprocess, sys, tempfile, time, urllib.request

root = pathlib.Path(__file__).resolve().parent.parent
port = os.environ.get("CRM_PORT", "8046")
env = os.environ | {"CRM_SEAL_KEY": "demo-only-seal-key-never-for-real-data-5f3a9c", "TZ": "America/Denver"}
people = root / "web/e2e/people.json"
sheet = "First Name,Last Name,Email,Company\n" + "".join(f"Ada{i},Quill,ada{i}@quill{i}.example.com,Quill {i}\n" for i in range(200))


def sh(at, *command, **more):
    done = subprocess.run(command, cwd=at, env=env | more, capture_output=True, text=True)
    if done.returncode:
        sys.exit(f"{' '.join(map(str, command))}\n{done.stdout}{done.stderr}")
    return done.stdout


def app(at, work):
    """An app folder whose build is done: the source as it is, and the server beside it."""
    work.mkdir()
    for f in at.iterdir():
        if f.name not in ("llocal.json", "server"):
            (work / f.name).symlink_to(f)
    recipe = json.loads((at / "llocal.json").read_text())
    (work / "llocal.json").write_text(json.dumps(recipe | {"build": "true"}))
    sh(at, "go", "build", "-o", work / "server", ".")
    return work


class Running:
    def __init__(self, at, data):
        self.at, self.data = at, data

    def __enter__(self):
        self.log = open(self.at / "log", "a")
        self.proc = subprocess.Popen([dev, "-addr", f"127.0.0.1:{port}", "-data", self.data, "-people", people], cwd=self.at, env=env, stdout=self.log, stderr=self.log)
        for _ in range(300):
            try:
                self.ask("GET", "/api/catalog")
                return self
            except OSError:
                time.sleep(0.1)
        sys.exit(f"it did not start: {(self.at / 'log').read_text()[-2000:]}")

    def __exit__(self, *_):
        self.proc.terminate()
        self.proc.wait()

    def ask(self, method, path, body=None):
        raw = body if isinstance(body, bytes) else None if body is None else json.dumps(body).encode()
        request = urllib.request.Request(f"http://127.0.0.1:{port}{path}", raw, {"Content-Type": "application/json"}, method=method)
        with urllib.request.urlopen(request) as answer:
            said = answer.read()
            return json.loads(said) if said else {}

    def work(self):
        while self.ask("POST", "/api/work").get("more"):
            pass


def moved_in(crm):
    raw = sheet.encode()
    run = crm.ask("POST", "/api/setup/imports", {"file_name": "contacts.csv", "total_bytes": len(raw)})["id"]
    crm.ask("PUT", f"/api/setup/imports/{run}/upload?offset=0", raw)
    crm.work()
    plan = crm.ask("GET", f"/api/setup/imports/{run}")
    crm.ask("PUT", f"/api/setup/imports/{run}/mapping", plan["mapping"])
    crm.ask("POST", f"/api/setup/imports/{run}/load", {"dry_run": False})
    # It goes on by itself too, beside what is asked here.
    for _ in range(120):
        crm.work()
        done = crm.ask("GET", f"/api/setup/imports/{run}")["run"]
        if done["state"] != "loading":
            break
        time.sleep(0.5)
    if done["state"] != "done":
        sys.exit(f"the file did not come across: {done}")


def held(data):
    """Every table's rows by its columns, and the changes to the tables that ran. The file is sound, or it stops here."""
    db = sqlite3.connect(f"file:{data}/app.db?mode=ro", uri=True)
    if (sound := db.execute("PRAGMA integrity_check").fetchall()) != [("ok",)] or (sound := db.execute("PRAGMA foreign_key_check").fetchall()):
        sys.exit(f"the file is not sound: {sound}")
    tables = {}
    for name, in db.execute("SELECT name FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'search%' AND name NOT LIKE 'sqlite_%'").fetchall():
        rows = db.execute(f'SELECT * FROM "{name}"')
        tables[name] = [d[0] for d in rows.description], rows.fetchall()
    db.close()
    return tables


def shape(data):
    """The tables, indexes and triggers as SQLite has them, but for the columns Setup made."""
    db = sqlite3.connect(f"file:{data}/app.db?mode=ro", uri=True)
    made = {name: re.sub(r"\s+", " ", re.sub(r"--[^\n]*", "", sql or "")) for name, sql in db.execute("SELECT name, sql FROM sqlite_schema WHERE name NOT LIKE 'sqlite_%'")}
    db.close()
    return {name: re.sub(r', "?\w+__c"? [^,)]*', "", sql) for name, sql in made.items() if "__c" not in name}


# What a version may bring more of: fields of its own with their choices, and its work.
GROWS = "_field", "_picklist_value", "job"


def same(before, after, retold=()):
    """What differs in the tables and columns there were, but for the values a change says anew."""
    for name, (columns, rows) in before.items():
        now, found = after[name]
        if len(found) < len(rows) or len(found) > len(rows) and name not in GROWS:
            yield f"{name}: {len(rows)} rows, then {len(found)}"
        elif name not in retold:
            at = [now.index(c) for c in columns]
            if lost := set(rows) - {tuple(row[i] for i in at) for row in found}:
                yield f"{name}: {len(lost)} rows changed, such as {next(iter(lost))}"


def update(tag, work):
    old, data, saved = work / "old", work / "data", work / "saved"
    old.mkdir()
    sh(root, "sh", "-c", f"git archive {tag} | tar x -C {old}")
    (old / "web/dist").symlink_to(root / "web/dist")
    sh(old, "go", "test", "-count=1", "-run", "TestSeed", "./app", CRM_SEED=str(data))
    before = app(old, work / "before")
    with Running(before, data) as crm:
        moved_in(crm)
    had = held(data)
    shutil.copytree(data, saved)

    with Running(now, data):
        pass
    has = held(data)
    ran = [m for m, in has["_migrations"][1]][len(had["_migrations"][1]):]
    wrong = list(same(had, has | {"_migrations": had["_migrations"]}, retold))
    with Running(now, work / "new"):
        pass
    fresh, updated = shape(work / "new"), shape(data)
    wrong += [f"{name} is not as a new install has it:\n    {updated.get(name)}\n    {fresh.get(name)}" for name in fresh.keys() | updated.keys() if fresh.get(name) != updated.get(name)]
    with Running(now, data) as crm:
        if "Ada7 Quill" not in json.dumps(crm.ask("GET", "/api/search?q=Ada7")):
            sys.exit("search finds nothing of the file moved in")
    if held(data)["_migrations"] != has["_migrations"]:
        wrong.append("a second start changed the tables again")

    with Running(before, saved) as crm:
        crm.ask("GET", "/api/records/lead?q=Quill")
    wrong += [f"put back, {line}" for line in same(had, held(saved))]
    if wrong:
        sys.exit(f"{tag}:\n  " + "\n  ".join(wrong))
    records = len(had["record"][1])
    print(f"{tag} to {this}: {records} records in {len(had)} tables, every row there; it ran {', '.join(ran)}; the copy put back opens whole")
    if keep := os.environ.get("KEEP"):
        shutil.copytree(data, keep, dirs_exist_ok=True)


# 082 says what each choice of a case's satisfaction and of a forecast category means, beside its value.
retold = ["_picklist_value"]
with tempfile.TemporaryDirectory(prefix="update.") as folder:
    folder = pathlib.Path(folder)
    if not (root / "web/dist/browser").exists():
        sys.exit("build the screens first: npm --prefix web ci && npm --prefix web run build")
    dev = folder / "llocal-dev"
    sh(root, "go", "build", "-o", dev, "llocal.app/kit/cmd/llocal-dev")
    now = app(root, folder / "now")
    this = re.search(r'Version = "(.+)"', (root / "app/version.go").read_text())[1]
    released = [tag for tag in sh(root, "git", "tag", "--list", "v*", "--sort=-v:refname").split() if tag != f"v{this}"]
    for tag in sys.argv[1:] or released[:1]:
        work = folder / tag
        work.mkdir()
        update(tag, work)
