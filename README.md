# smart_grecording (Go)

A Go port of [fumirata/smart_grecording](https://github.com/fumirata/smart_grecording). It wraps a Steam game launch. Before the game starts, it switches OBS to a scene named after the game's `steamapps\common\<Game>` folder and creates that scene if it doesn't exist. OBS records while the game runs, and recording stops when the game exits. If the first process is a launcher that exits right away, the tool follows the child process it spawned.

## Build

```powershell
go build -o smart_grecording.exe .
```

## Use

1. In OBS, open Tools → WebSocket Server Settings and enable the server (default port 4455).
2. In Steam, open the game's Properties and set Launch Options to `"C:\path\to\smart_grecording.exe" %command%`.

Optional environment variables:

| Variable | Default |
|---|---|
| `SMART_GRECORDING_OBS_URL` | `ws://127.0.0.1:4455` |
| `SMART_GRECORDING_OBS_PASSWORD` | *(empty: no authentication)* |

On error, the tool waits for you to press Enter so the console window stays open, which matches the original's `system("pause")`.
