---
name: fujinet-atari
description: What the FujiNet lets an Atari app do - fetch web data, JSON, HTML, TCP and UDP, saved settings and high scores (app keys), date and time - with fujinet-lib. Read before using the network or saving anything.
---

# FujiNet from the Atari

The user's Atari has a FujiNet: Wi-Fi, TLS and parsers live there, and the Atari reads the
result. fujinet-lib 5.1.1 is linked already. The headers in `_cache/fujinet-lib/5.1.1-atari/` are
the reference; `.agents/skills/fujinet-atari/examples/web.c` is a complete
program to start from.

## Reading from the web

    network_init();
    network_open(spec, OPEN_MODE_HTTP_GET, OPEN_TRANS_NONE);
    network_json_parse(spec);
    network_json_query(spec, "/current/temp", buffer);
    network_close(spec);

`spec` is `"N:HTTPS://host/path"`; use `N1:` to `N4:` for several at once, and pass the same text to
every call. Functions return `FN_ERR_OK` or an error; queries return a length, negative for an
error, and **0 or an empty string if the path is not there**. Check every call, always
close, and show the user a plain message with a way to try again.

- **The buffer must fit the answer.** A query writes all of it. Ask for single values, not objects.
- JSON paths go by name and index: `/items/0/name`. Loop over an index until the answer is empty.
- `network_html_parse` and `network_html_query` take CSS selectors; the same query again gives the
  next match. Pages change; prefer an API.
- Without a parser, `network_read` returns the raw bytes; it waits until the buffer is full or the
  data ends. `network_read_nb` returns what is there.
- Text comes as sent: UTF-8 with `\n` line ends. Replace what ATASCII lacks.
- POST: `network_open(spec, OPEN_MODE_HTTP_POST, OPEN_TRANS_NONE)`, then `network_http_post`.
- Don't fetch in the game loop: a call blocks for up to several seconds. Show "Loading".

Choose services that need no key, and tell the user which one the app uses. You have no network
here, so **you cannot check an address or the shape of its answer**: use well-known, stable APIs,
handle missing fields, and say in your answer that the network part is untested.

## Other protocols

`N:TCP://host:port/` (add `TLS` with `N:TLS://`), `N:UDP://`, `N:TELNET://`, `N:FTP://`, `N:TNFS://`,
`N:SMB://`. With `network_status(spec, &waiting, &connected, &error)` you see how many bytes wait
and whether the other side is still there.

## Saving settings and scores

App keys are small values on the FujiNet's SD card:

    fuji_set_appkey_details(creator, app, DEFAULT);     /* 64 bytes per key */
    fuji_write_appkey(key, length, data);
    fuji_read_appkey(key, &length, data);               /* false if there is none */

Use creator id `0xF1A9` for Fujimagine apps, any app id from 0 to 255 that you choose for this app
and keep, and keys from 0 up. Reading needs a 64-byte buffer. Without an SD card both return false:
go on without saving.

## Date and time

`clock_get_time(buffer, SIMPLE_BINARY)` from `fujinet-clock.h` gives 7 bytes: century, year in it,
month, day, hour, minute, second, in the time zone set on the FujiNet.

## Limits

- Without a FujiNet or Wi-Fi calls fail after a delay. The app must still show something sensible.
- Large pictures: fetch small, prepared data, or read it in pieces straight into screen memory.
