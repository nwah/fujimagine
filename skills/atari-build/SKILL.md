---
name: atari-build
description: Building the app with cc65 and MekkoGX - folder layout, memory map, compiler limits, and fixes for common build failures. Read before the first build or when one fails.
---

# Building

    .fujimagine/fujimagine build

writes `r2r/atari/app.com` (the program) and `r2r/atari/app.atr` (a disk with it). Every `.c` and
`.s` file in `src/` is compiled; there is nothing to register. `build/app.map` shows sizes.

- `Makefile`: `PRODUCT`, `SRC_DIRS`, `CFLAGS`, `LDFLAGS`. Change it as needed; keep `PRODUCT = app`.
- `mekkogx/` and `_cache/`: the build system, fujinet-lib and the disk loader. **Don't edit them.**
- `src/help_key.s`: the HELP key, see fujimagine-workflow. **Don't edit it.**
- To start clean: `.fujimagine/fujimagine build clean`. It leaves `_cache/` alone.
- Always build with that command. The compiler may be in a container that only it can reach, so
  `make` or `cl65` may be missing from your shell; that is normal. When it ran in the container, all
  its output is in `.fujimagine/build.log`.
- Don't install tools; there is no network. If the command says that it cannot build, tell the user.

After adding `-D` flags or changing the Makefile, touch the sources: objects are not rebuilt for it.

## The compiler

cc65 compiles C89 with some C99. No `float` or `double`, no struct passed by value to speak of, no
variable-length arrays. Declarations go at the top of a block. `int` is 16 bits, `char` is unsigned.

For speed, which is always short on a 1.79 MHz 6502:

- use `unsigned char` wherever the value fits; avoid `int` loop counters and `long`
- put hot variables in `static` or file scope; `-Cl` already makes locals static, so **functions
  must not be recursive** (or be marked with `#pragma static-locals (push, off)`)
- index arrays with an `unsigned char`; keep tables of up to 256 bytes; use tables for multiplying
  by 40 and for sine
- avoid `*`, `/` and `%` by anything but powers of two in inner loops
- `printf` costs about 2.5K and is slow; `cputs`, `utoa` and own number routines are better
- move the inner loops to assembly (`.s`, ca65) when the rest is right

Text: strings are translated to ATASCII (`\n` is $9B). Including a fujinet-lib header turns the
translation off for `[ ] \ ^ _ { | } ~` and the backquote. Bytes written straight to screen memory
must be screen codes: ATASCII $00-$1F is +$40, $20-$5F is -$20, $60-$7F is unchanged, +$80 is inverse.

## Memory with BASIC off

| Address | Use |
|---|---|
| $0082-$00FF | cc65 zero page; a program may add a few bytes with `.segment "ZEROPAGE"` |
| $0600-$06FF | free page |
| $0700-$097F | the disk loader: nothing may load here |
| $2000 | program start (code, data, BSS upwards) |
| below MEMTOP | cc65 stack, 2K, growing down |
| MEMTOP-$BFFF | display list and screen; 1K in GRAPHICS 0, 8K in GRAPHICS 8 and 15 |
| $C000-$CFFF, $D800-$FFFF | OS ROM; $D000-$D7FF is hardware |

About 37K is free in GRAPHICS 0. The map file's segment list shows where BSS ends; keep it, plus
the stack, below the screen of the largest mode you use. If BASIC happens to be on, $A000-$BFFF is
taken as well; an app that stays below about $9000 works either way.

cc65 puts its stack right below the GRAPHICS 0 screen, so a larger screen has no room and
`_graphics()` returns -1 unless memory is reserved at link time. The Makefile reserves 1K, enough for
GRAPHICS 12. For the 8K modes (8 to 11, 15) set `__RESERVED_MEMORY__=0x2000` there.

## When it fails

| Message | Cause |
|---|---|
| `Segment "BSS" overflows memory area` | too big: shrink tables and buffers, drop printf |
| `Unresolved external '_foo'` | file not in `src/`, a missing `.export _foo` in assembly, or a function in another library |
| `Constant expression expected`, `Expression expected` | declaration after a statement, or C99 the compiler lacks |
| `Range error` in assembly | a branch longer than 127 bytes: branch around a `jmp` |
| `_graphics()` returns -1 | reserve more memory for the screen, see above |
| screen garbage, then a crash | stack or BSS runs into the screen; or an array overrun |
| starts, then returns to READY or the self test | `main` returned; loop forever or wait for a key |
