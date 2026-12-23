# Atari link protocol, version 3

One TCP connection from the frontend (through the FujiNet) to the server, port 6580.
Both directions carry records:

    type (1 byte)  length (1 byte, 0-250)  payload (length bytes)

A record may arrive split over several reads, and one read may hold several records.
Unknown types are skipped using their length. Text is printable ATASCII ($20-$5F, $61-$7A,
$7C), never terminated or padded. The server converts, wraps and pages everything; the
frontend only draws what it is told.

## Frontend to server

| Type | Payload | Meaning |
|---|---|---|
| `H` | version (3), chat rows, list rows, shows (0 chat, 1 just started, 2 menu, 3 prompt) | First record on a connection. The server answers with the view to go on with. After a start that is the chat of the app the Atari comes back from, else the chat the agent works on, else the prompt. |
| `L` | page (from 0) | Show the project list. |
| `O` | item | Open item (from 0) of the list page last sent. |
| `N` | | Start a new project (shows an empty chat; the first `S` creates it). |
| `S` | text, 0-240 characters | Say something to the agent. Empty only in states 2 and 5: "you choose", "build it". |
| `X` | | Stop the agent. |
| `R` | | Run the latest build. |
| `G` | pages back (0 = newest) | Show an older page of the open chat. |
| `M` | | Leave the menu: show what was open before it. |
| `K` | | Are you there? Sent after 30 s of silence. |

## Server to frontend

| Type | Payload | Meaning |
|---|---|---|
| `P` | page, page count (at least 1), item count | Switch to the list view and clear it. That many `p` follow. |
| `p` | state, name (1-30 characters) | One project, in order. |
| `C` | page back, more older pages (0/1), name (0-24 characters) | Switch to the chat view and clear it. `l` records follow. Without a name it is the prompt for a new app. |
| `l` | who, text (0-38 characters) | One chat line, appended at the bottom; scroll if full. |
| `s` | state, text (0-38 characters) | Status line of the open chat. |
| `b` | build number (2 bytes, low first; 0 = none) | Latest build of the open chat. |
| `r` | HELP works (0/1), name (0-24 characters) | The build is on D1: close the connection, show how to get back, and cold start. |
| `i` | text (0-38 characters) | What the agent is doing, for the menu. Follows the `p` records. |
| `e` | text (0-38 characters) | A request failed. Show it on the status line. |
| `k` | | Answer to `K`. |

- who: 0 you, 1 agent, 2 system, 3 blank line
- state: 0 idle, 1 working, 2 question for you, 3 build ready, 4 failed, 5 plan to approve

`C` is always followed by its `l` records, an `s` and a `b`.

New lines are sent only while page 0 is showing. After 90 s without any record from the
server, the frontend reconnects.

## Finding the server

The frontend image holds the text `FUJIMAGINE-SLOT:` followed by one byte, the host slot
(from 0) that names this computer, as a bare host name or address. Setup fills it in; the text must
therefore lie within one sector of the disk. The frontend reads that slot's name with
the Fuji command READ HOST SLOTS and opens `N1:TCP://<name>:6580/`.
