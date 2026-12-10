# Oracle SQL subject

Learners write SQL and PL/SQL in real `sqlplus` against a real Oracle database, from the same browser lab. DB links go between two real databases.

## How it fits together

```
browser lab (Rocky 9, unkernel)            server
  sqlplus  ── disk vm/oracle.erofs           Go app
     │        (read lazily, only on            ├─ /lab/net  Wisp proxy: opens ONLY oracle:1521
     │         Oracle pages)                   ├─ /api/oracle/account, /reset
     └── host "oracle":1521 ── WebSocket ──────┤
                                               └─ internal/oracle: accounts, setup
                                                        │
                                         Oracle Database 23ai Free (one container)
                                           ├─ FREEPDB1   alias LAB    (main)
                                           └─ REMOTEPDB  alias REMOTE (for DB links, made by the app)
```

- **One database for everyone.** Each learner gets their own Oracle user `LW_xxxxxxxxxx`, with the same name and password in both PDBs. It is made on first use. Its password is stored in `oracle_accounts`.
- **Checker:** every exercise gets fresh `LV_...` users, which are dropped afterwards. The lab helper boots one Oracle machine (sqlplus disk + network), snapshots it, and restores it in about 0.3 s per exercise.
- **In the lab:** `ORA_USER` and `ORA_PASS` are set everywhere. `/etc/oracle/tnsnames.ora` has `LAB` and `REMOTE`. The app also adds `LAB` and `REMOTE` (with `localhost`) to the server's own tnsnames, so `USING 'remote'` works inside a DB link.
- **Locked down:** the proxy opens nothing but the database. Learners have schema-owner rights only: tables, views, PL/SQL, synonyms, materialized views and private DB links, 64 MB quota, limits per call. Without a session nobody gets an account.
- **Throwaway:** the database can be thrown away. Missing users are made again. The learner's lab notices the new account (epoch) and runs the setups again.
- **Small:** the app lowers Oracle's memory (SGA 640M, PGA 128M, 120 processes). That's about 1.1 GB instead of 2 GB, after one Oracle restart. `sqlplus` is a separate disk (66 MB), so Linux learners never download it. Oracle learners only read the parts sqlplus touches.
- **No ORACLE_URL:** the subject is off. The autopilot skips it, so no AI money is spent.

## SQL window

On Oracle days the lab panel has two modes: **SQL** (default) and **Terminal**. The SQL window works like a desktop SQL tool:

- Tabs (kept in the browser), an editor with highlighting, **Run** (F8: everything or the selection), Ctrl+Enter (the statement at the cursor), Stop (Esc).
- A **LAB / REMOTE** switch per tab, an **Objects** list (click inserts the name, double click opens the data or the source).
- Results: an Output log (messages, DBMS_OUTPUT, errors with the line marked in the editor) and one grid per query (first 500 rows, sortable). DESCRIBE is a grid too.
- **Commit / Rollback** appear while a transaction is open. The checker is another session, so it only sees committed rows.
- Under it is the learner's own sqlplus in the lab, on pipes (no terminal), one session per database, in CSV mode. sqlplus formatting commands (SET, COLUMN ...) are skipped there. An example that is a single sqlplus heredoc opens in a SQL tab when its Run button is pressed.
- Code: `web/js/sqlws.ts` (splitter, session, CSV parser, UI), styles at the end of `web/css/app.css`, strings `sql*` in `i18n/strings.json`.

## Settings

| Env | Value |
|---|---|
| `ORACLE_URL` | `oracle://sys:PASSWORD@HOST:1521/FREE` (the CDB root, as SYS) |
| `ORACLE_LAB_PDB` | optional, default `FREEPDB1` |
| `ORACLE_REMOTE_PDB` | optional, default `REMOTEPDB` (made on first start, about 13 s) |
| `AUTOPILOT_SUBJECTS` | optional, for example `oracle`: the autopilot works only on these subjects |

## Files

- `internal/oracle/oracle.go`: setup, accounts, checker accounts, memory tuning, server aliases.
- `internal/oracle/proxy.go`: the Wisp proxy.
- `internal/ai/pack_oracle.go`: the prompt pack (lab facts, teaching rules, the sqlplus exercise contract).
- `lab/personalize.mjs` and `web/js/personalize.ts`: `oracleScript` (mount, aliases, env).
- `rootfs/oracle/build.sh`: builds `out/oracle.erofs` from Oracle's Instant Client (Basic Light + SQL*Plus, ARM64).
- `vm.lock.json` `extras`: the disk's sha256. `scripts/fetch-vm.mjs` copies it from `out/` or accepts a file uploaded into `vm/`.
- `internal/lab/oracle_e2e_test.go`: end to end check (`ORACLE_E2E=1`).

## Prod

Oracle runs as its own container next to RivetPanel on the server (not a RivetPanel app: its image apps are capped at 2 GiB):

```bash
sudo docker run -d --name learn-oracle --restart unless-stopped --network rivetpanel-apps --network-alias learn-oracle --memory 2560m -e ORACLE_PASSWORD='LettersAndDigits' -v learn-oracle-data:/opt/oracle/oradata gvenzl/oracle-free:23-slim-faststart
```

Then `ORACLE_URL=oracle://sys:LettersAndDigits@learn-oracle:1521/FREE` on the app, restart the app (it makes REMOTEPDB and tunes memory), and restart Oracle once (`sudo docker restart learn-oracle`): about 1.3 GB afterwards. `vm/oracle.erofs` goes into the app's workspace `vm/` folder.

## Local

```bash
docker run -d --name learn-linux-ora -p 127.0.0.1:1521:1521 -e ORACLE_PASSWORD=devOracle1 gvenzl/oracle-free:23-slim-faststart
echo 'ORACLE_URL=oracle://sys:devOracle1@127.0.0.1:1521/FREE' >> .env
bash rootfs/oracle/build.sh && node scripts/fetch-vm.mjs
R=$PWD; set -a; . ./.env; set +a; LAB_SCRIPT=$R/lab/server.mjs VM_DIR=$R/vm ORACLE_E2E=1 go test ./internal/lab -run TestOracleE2E -v
```
